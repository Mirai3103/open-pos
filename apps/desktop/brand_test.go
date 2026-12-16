package main

import "testing"

func TestLoadDesktopBrand(t *testing.T) {
	b := loadDesktopBrand()
	if b.AppName == "" || b.Description == "" || b.WindowTitle == "" {
		t.Fatalf("expected non-empty desktop brand fields, got %+v", b)
	}
}
