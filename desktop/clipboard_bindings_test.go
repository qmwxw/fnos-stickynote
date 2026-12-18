package main

import (
	"context"
	"errors"
	"testing"
)

func TestReadClipboardText_NotReady(t *testing.T) {
	svc := &LocalService{}
	_, err := svc.ReadClipboardText()
	if err == nil {
		t.Fatal("expected error when ctx is nil")
	}
}

func TestReadClipboardText_SuccessAndError(t *testing.T) {
	orig := clipboardGetText
	t.Cleanup(func() { clipboardGetText = orig })

	svc := &LocalService{ctx: context.Background()}

	clipboardGetText = func(_ context.Context) (string, error) {
		return "hello clipboard", nil
	}
	got, err := svc.ReadClipboardText()
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got != "hello clipboard" {
		t.Fatalf("want 'hello clipboard', got %q", got)
	}

	clipboardGetText = func(_ context.Context) (string, error) {
		return "", errors.New("clip unavailable")
	}
	if _, err := svc.ReadClipboardText(); err == nil {
		t.Fatal("expected error from clipboard provider")
	}
}
