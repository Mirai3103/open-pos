package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"
)

type ManagerInput struct {
	DisplayName string
	LoginCode   string
	Pin         string
	ConfirmPin  string
}

type FieldErrors map[string]string

func ValidateManagerInput(in ManagerInput) FieldErrors {
	errs := FieldErrors{}

	name := strings.TrimSpace(in.DisplayName)
	nameRunes := len([]rune(name))
	if nameRunes < 2 || nameRunes > 120 {
		errs["display_name"] = "Tên hiển thị phải từ 2 đến 120 ký tự."
	}

	code := strings.TrimSpace(in.LoginCode)
	codeRunes := []rune(code)
	if len(codeRunes) < 2 || len(codeRunes) > 24 || !isAlphanumUnicode(codeRunes) {
		errs["login_code"] = "Mã đăng nhập từ 2–24 ký tự, chỉ gồm chữ và số."
	}

	if len(in.Pin) < 4 || len(in.Pin) > 8 || !isASCIIOnlyDigits(in.Pin) {
		errs["pin"] = "Mã PIN phải gồm từ 4 đến 8 chữ số."
	}

	if in.ConfirmPin != in.Pin {
		errs["confirm_pin"] = "Mã PIN xác nhận không khớp."
	}
	return errs
}

func BootstrapManager(ctx context.Context, client *http.Client, baseURL string, in ManagerInput) error {
	if errs := ValidateManagerInput(in); len(errs) > 0 {
		return fmt.Errorf("thông tin quản lý không hợp lệ")
	}
	if client == nil {
		client = http.DefaultClient
	}
	payload := map[string]string{
		"display_name": strings.TrimSpace(in.DisplayName),
		"login_code":   strings.TrimSpace(in.LoginCode),
		"pin":          in.Pin,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	endpoint := strings.TrimRight(baseURL, "/") + "/api/v1/auth/bootstrap"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("call auth bootstrap: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusConflict {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return fmt.Errorf("tạo tài khoản quản lý thất bại (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
}

func isAlphanumUnicode(rs []rune) bool {
	for _, r := range rs {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			return false
		}
	}
	return true
}

func isASCIIOnlyDigits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
