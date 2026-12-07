package httpserver

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	qr "github.com/FaolanBig/qr-code_api_server/internal/qrcode"
	"github.com/go-chi/chi/v5"
	"github.com/xuri/excelize/v2"
)

const maxBatchZipBytes = 64 << 20

type batchRequest struct {
	Items    []map[string]any `json:"items,omitempty"`
	Values   string           `json:"values,omitempty"`
	Size     int              `json:"size,omitempty"`
	Recovery string           `json:"recovery,omitempty"`
	logoFields
}

var batchPrimaryFields = map[string]string{
	"url": "url", "text": "text", "vcard": "first_name", "wifi": "ssid",
	"calendar": "title", "email": "email", "sms": "phone", "number": "number",
	"geolocation": "latitude", "file": "base64_content",
}

func (s *Server) batchQR(w http.ResponseWriter, r *http.Request) {
	payloadType := chi.URLParam(r, "type")
	if _, ok := batchPrimaryFields[payloadType]; !ok {
		writeError(w, http.StatusBadRequest, "unsupported QR code type")
		return
	}

	var body batchRequest
	var multipartLogo []byte
	var inputFile []byte
	var inputFilename string

	if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		var ok bool
		multipartLogo, inputFile, inputFilename, ok = s.decodeBatchMultipart(w, r, &body)
		if !ok {
			return
		}
	} else if !decodeJSON(w, r, &body) {
		return
	}
	if len(body.Items) > s.batchMaxItems {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("batch contains %d inputs; maximum is %d", len(body.Items), s.batchMaxItems))
		return
	}

	items, err := s.batchItems(payloadType, body, inputFile, inputFilename, s.batchMaxItems)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(items) == 0 {
		writeError(w, http.StatusBadRequest, "batch contains no inputs")
		return
	}
	if len(items) > s.batchMaxItems {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("batch contains %d inputs; maximum is %d", len(items), s.batchMaxItems))
		return
	}

	options, err := s.imageOptions(body.Recovery, body.Size, body.ShowLogo, body.LogoPNGBase64, multipartLogo)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var zipBuffer bytes.Buffer
	zipWriter := zip.NewWriter(&zipBuffer)
	manifestBuffer := &bytes.Buffer{}
	manifest := csv.NewWriter(manifestBuffer)
	_ = manifest.Write([]string{"row", "filename", "status", "error"})

	for index, item := range items {
		payload, payloadErr := batchPayload(payloadType, item)
		filename := fmt.Sprintf("qr-%03d.png", index+1)
		if payloadErr == nil {
			result, generateErr := qr.Generate(payloadType, payload, options)
			if generateErr == nil {
				pngData, decodeErr := base64.StdEncoding.DecodeString(result.PNGBase64)
				if decodeErr == nil {
					entry, createErr := zipWriter.Create(filename)
					if createErr == nil {
						if _, writeErr := entry.Write(pngData); writeErr == nil {
							_ = manifest.Write([]string{strconv.Itoa(index + 1), filename, "success", ""})
							continue
						}
					}
				}
				payloadErr = fmt.Errorf("unable to create QR image")
			} else {
				payloadErr = generateErr
			}
		}
		_ = manifest.Write([]string{strconv.Itoa(index + 1), filename, "error", payloadErr.Error()})
	}
	manifest.Flush()
	if err := manifest.Error(); err != nil {
		writeError(w, http.StatusInternalServerError, "unable to create batch manifest")
		return
	}
	manifestEntry, err := zipWriter.Create("manifest.csv")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "unable to create batch ZIP")
		return
	}
	if _, err := manifestEntry.Write(manifestBuffer.Bytes()); err != nil {
		writeError(w, http.StatusInternalServerError, "unable to create batch manifest")
		return
	}
	if err := zipWriter.Close(); err != nil {
		writeError(w, http.StatusInternalServerError, "unable to finalize batch ZIP")
		return
	}
	if zipBuffer.Len() > maxBatchZipBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "batch ZIP exceeds maximum size")
		return
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=qr-batch-%s-%d.zip", payloadType, time.Now().Unix()))
	w.Header().Set("Content-Length", strconv.Itoa(zipBuffer.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(zipBuffer.Bytes())
}

func (s *Server) decodeBatchMultipart(w http.ResponseWriter, r *http.Request, body *batchRequest) ([]byte, []byte, string, bool) {
	const bodyLimit = int64(maxRequestBytes)
	r.Body = http.MaxBytesReader(w, r.Body, bodyLimit)
	if err := r.ParseMultipartForm(bodyLimit); err != nil {
		writeError(w, http.StatusBadRequest, "invalid multipart request: "+err.Error())
		return nil, nil, "", false
	}
	defer r.MultipartForm.RemoveAll()

	for name, values := range r.MultipartForm.Value {
		if len(values) == 0 {
			continue
		}
		switch name {
		case "values":
			body.Values = values[0]
		case "size":
			parsed, err := strconv.Atoi(values[0])
			if err != nil {
				writeError(w, http.StatusBadRequest, "size must be an integer")
				return nil, nil, "", false
			}
			body.Size = parsed
		case "recovery":
			body.Recovery = values[0]
		case "show_logo":
			parsed, err := strconv.ParseBool(values[0])
			if err != nil {
				writeError(w, http.StatusBadRequest, "show_logo must be true or false")
				return nil, nil, "", false
			}
			body.ShowLogo = parsed
		case "logo_png_base64":
			body.LogoPNGBase64 = values[0]
		default:
			writeError(w, http.StatusBadRequest, "unknown multipart field: "+name)
			return nil, nil, "", false
		}
	}

	var logo []byte
	for _, fieldName := range []string{"logo", "logo_file"} {
		files := r.MultipartForm.File[fieldName]
		if len(files) == 0 {
			continue
		}
		if len(files) != 1 {
			writeError(w, http.StatusBadRequest, "exactly one logo file is allowed")
			return nil, nil, "", false
		}
		file, err := files[0].Open()
		if err != nil {
			writeError(w, http.StatusBadRequest, "unable to open uploaded logo")
			return nil, nil, "", false
		}
		logo, err = io.ReadAll(io.LimitReader(file, int64(s.logoMaxBytes)+1))
		file.Close()
		if err != nil {
			writeError(w, http.StatusBadRequest, "unable to read uploaded logo")
			return nil, nil, "", false
		}
		if len(logo) > s.logoMaxBytes {
			writeError(w, http.StatusBadRequest, "logo exceeds maximum size")
			return nil, nil, "", false
		}
		break
	}

	var input []byte
	inputName := ""
	for _, fieldName := range []string{"batch_file", "csv_file", "xlsx_file", "file"} {
		files := r.MultipartForm.File[fieldName]
		if len(files) == 0 {
			continue
		}
		if len(files) != 1 {
			writeError(w, http.StatusBadRequest, "exactly one batch file is allowed")
			return nil, nil, "", false
		}
		file, err := files[0].Open()
		if err != nil {
			writeError(w, http.StatusBadRequest, "unable to open batch file")
			return nil, nil, "", false
		}
		input, err = io.ReadAll(io.LimitReader(file, bodyLimit+1))
		file.Close()
		if err != nil {
			writeError(w, http.StatusBadRequest, "unable to read batch file")
			return nil, nil, "", false
		}
		if len(input) > int(bodyLimit) {
			writeError(w, http.StatusBadRequest, "batch file exceeds maximum size")
			return nil, nil, "", false
		}
		inputName = files[0].Filename
		break
	}
	for fieldName := range r.MultipartForm.File {
		recognized := fieldName == "logo" || fieldName == "logo_file" ||
			fieldName == "batch_file" || fieldName == "csv_file" ||
			fieldName == "xlsx_file" || fieldName == "file"
		if !recognized {
			writeError(w, http.StatusBadRequest, "unknown multipart file: "+fieldName)
			return nil, nil, "", false
		}
	}
	return logo, input, inputName, true
}

func (s *Server) batchItems(payloadType string, body batchRequest, input []byte, inputName string, maxItems int) ([]map[string]any, error) {
	if len(input) > 0 {
		lowerName := strings.ToLower(inputName)
		switch {
		case strings.HasSuffix(lowerName, ".csv"):
			return parseBatchCSV(input, maxItems)
		case strings.HasSuffix(lowerName, ".xlsx"):
			return parseBatchXLSX(input, maxItems)
		default:
			return nil, fmt.Errorf("batch file must be .csv or .xlsx")
		}
	}
	if len(body.Items) > 0 {
		return body.Items, nil
	}
	if strings.TrimSpace(body.Values) == "" {
		return nil, nil
	}

	primary := batchPrimaryFields[payloadType]
	var items []map[string]any
	for _, line := range strings.Split(strings.ReplaceAll(body.Values, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(items) >= maxItems {
			return nil, fmt.Errorf("batch contains %d inputs; maximum is %d", len(items)+1, maxItems)
		}
		item := map[string]any{}
		if payloadType == "geolocation" {
			parts := strings.Split(line, ",")
			if len(parts) >= 2 {
				if latitude, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64); err == nil {
					item["latitude"] = latitude
				}
				if longitude, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64); err == nil {
					item["longitude"] = longitude
				}
				if len(parts) >= 3 {
					item["label"] = strings.TrimSpace(strings.Join(parts[2:], ","))
				}
			} else {
				item[primary] = line
			}
		} else if payloadType == "wifi" {
			parts := strings.Split(line, ",")
			item["ssid"] = strings.TrimSpace(parts[0])
			if len(parts) >= 2 {
				item["password"] = strings.TrimSpace(parts[1])
			}
			item["security"] = "WPA"
			if len(parts) >= 3 {
				item["security"] = strings.ToUpper(strings.TrimSpace(parts[2]))
			}
			if len(parts) >= 4 {
				hidden, _ := strconv.ParseBool(strings.TrimSpace(parts[3]))
				item["hidden"] = hidden
			}
		} else if payloadType == "file" {
			item["base64_content"] = line
			item["filename"] = fmt.Sprintf("file-%03d.bin", len(items)+1)
			item["mime_type"] = "application/octet-stream"
		} else {
			item[primary] = line
		}
		items = append(items, item)
	}
	return items, nil
}

func parseBatchCSV(data []byte, maxItems int) ([]map[string]any, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	records := make([][]string, 0, maxItems+1)
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("invalid CSV: %w", err)
		}
		if len(records) == 0 {
			records = append(records, record)
			continue
		}
		if len(records)-1 >= maxItems {
			return nil, fmt.Errorf("batch contains %d inputs; maximum is %d", len(records), maxItems)
		}
		records = append(records, record)
	}
	return recordsToItems(records)
}

func parseBatchXLSX(data []byte, maxItems int) ([]map[string]any, error) {
	workbook, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{
		RawCellValue:      true,
		UnzipSizeLimit:    12 << 20,
		UnzipXMLSizeLimit: 8 << 20,
		TmpDir:            "/tmp",
	})
	if err != nil {
		return nil, fmt.Errorf("invalid XLSX: %w", err)
	}
	defer workbook.Close()
	name := workbook.GetSheetName(workbook.GetActiveSheetIndex())
	if name == "" {
		return nil, fmt.Errorf("XLSX contains no worksheets")
	}
	rows, err := workbook.Rows(name)
	if err != nil {
		return nil, fmt.Errorf("unable to read XLSX worksheet: %w", err)
	}
	defer rows.Close()

	var headers []string
	items := make([]map[string]any, 0, maxItems)
	rowIndex := 0
	for rows.Next() {
		record, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return nil, fmt.Errorf("unable to read XLSX row: %w", err)
		}
		if rowIndex == 0 {
			headers = make([]string, len(record))
			for index, header := range record {
				headers[index] = strings.TrimPrefix(strings.TrimSpace(header), "\ufeff")
			}
			if len(headers) > 100 {
				return nil, fmt.Errorf("batch file contains more than 100 columns")
			}
			rowIndex++
			continue
		}
		if len(items) >= maxItems {
			return nil, fmt.Errorf("batch contains %d inputs; maximum is %d", len(items)+1, maxItems)
		}
		item := map[string]any{}
		empty := true
		for index, header := range headers {
			if header == "" {
				continue
			}
			value := ""
			if index < len(record) {
				value = strings.TrimSpace(record[index])
			}
			if value != "" {
				empty = false
			}
			item[header] = value
		}
		if !empty {
			items = append(items, item)
		}
		rowIndex++
	}
	if err := rows.Error(); err != nil {
		return nil, fmt.Errorf("unable to read XLSX worksheet: %w", err)
	}
	if len(headers) == 0 {
		return nil, fmt.Errorf("batch file has no rows")
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("batch contains no inputs")
	}
	return items, nil
}

func recordsToItems(records [][]string) ([]map[string]any, error) {
	if len(records) == 0 {
		return nil, fmt.Errorf("batch file has no rows")
	}
	if len(records[0]) > 100 {
		return nil, fmt.Errorf("batch file contains more than 100 columns")
	}
	headers := make([]string, len(records[0]))
	for index, header := range records[0] {
		headers[index] = strings.TrimPrefix(strings.TrimSpace(header), "\ufeff")
	}
	items := make([]map[string]any, 0, len(records)-1)
	for _, record := range records[1:] {
		item := map[string]any{}
		empty := true
		for index, header := range headers {
			if header == "" {
				continue
			}
			value := ""
			if index < len(record) {
				value = strings.TrimSpace(record[index])
			}
			if value != "" {
				empty = false
			}
			item[header] = value
		}
		if !empty {
			items = append(items, item)
		}
	}
	return items, nil
}

func batchPayload(payloadType string, item map[string]any) (string, error) {
	switch payloadType {
	case "url":
		return qr.URLPayload(stringValue(item, "url"))
	case "text":
		return qr.TextPayload(stringValue(item, "text"))
	case "vcard":
		return qr.VCardPayload(stringValue(item, "first_name"), stringValue(item, "last_name"), stringValue(item, "organization"), stringValue(item, "title"), stringValue(item, "phone"), stringValue(item, "email"), stringValue(item, "website"), stringValue(item, "address"))
	case "wifi":
		security := stringValue(item, "security")
		if security == "" {
			security = "WPA"
		}
		return qr.WiFiPayload(stringValue(item, "ssid"), stringValue(item, "password"), security, boolValue(item, "hidden"))
	case "calendar":
		return qr.CalendarPayload(stringValue(item, "title"), stringValue(item, "description"), stringValue(item, "location"), stringValue(item, "start"), stringValue(item, "end"), stringValue(item, "timezone"), boolValue(item, "all_day"))
	case "email":
		return qr.EmailPayload(stringValue(item, "email"), stringValue(item, "subject"), stringValue(item, "body"))
	case "sms":
		return qr.SMSPayload(stringValue(item, "phone"), stringValue(item, "body"))
	case "number":
		return qr.NumberPayload(stringValue(item, "number"))
	case "geolocation":
		latitude, latErr := floatValue(item, "latitude")
		longitude, lonErr := floatValue(item, "longitude")
		if latErr != nil || lonErr != nil {
			return "", fmt.Errorf("latitude and longitude are required")
		}
		return qr.GeolocationPayload(latitude, longitude, stringValue(item, "label"))
	case "file":
		return qr.FilePayload(stringValue(item, "filename"), stringValue(item, "mime_type"), stringValue(item, "base64_content"))
	default:
		return "", fmt.Errorf("unsupported QR code type")
	}
}

func stringValue(item map[string]any, name string) string {
	value, ok := item[name]
	if !ok || value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return strings.TrimSpace(text)
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func boolValue(item map[string]any, name string) bool {
	value, ok := item[name]
	if !ok || value == nil {
		return false
	}
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		parsed, _ := strconv.ParseBool(strings.TrimSpace(typed))
		return parsed
	default:
		return false
	}
}

func floatValue(item map[string]any, name string) (float64, error) {
	value, ok := item[name]
	if !ok || value == nil {
		return 0, fmt.Errorf("%s is required", name)
	}
	switch typed := value.(type) {
	case float64:
		return typed, nil
	case float32:
		return float64(typed), nil
	case int:
		return float64(typed), nil
	case string:
		return strconv.ParseFloat(strings.TrimSpace(typed), 64)
	default:
		return 0, fmt.Errorf("%s is invalid", name)
	}
}
