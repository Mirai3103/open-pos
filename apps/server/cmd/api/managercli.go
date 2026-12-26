package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/config"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database"
	"github.com/Mirai3103/open-pos/apps/server/internal/staff"
	"github.com/google/uuid"
)

// The launcher runs these one-shot commands to reset a Manager's PIN from the
// host PC. They neither migrate the database nor start the web server.

const (
	managerCommandTimeout = 20 * time.Second
	maxPINResetInput      = 4 << 10
)

type pinResetInput struct {
	StaffID uuid.UUID `json:"staff_id"`
	PIN     string    `json:"pin"`
}

func openCommandDatabase(ctx context.Context) (*sql.DB, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	return database.Connect(ctx, cfg.DatabaseURL)
}

func listManagersFromDatabase(ctx context.Context) ([]staff.ManagerRef, error) {
	db, err := openCommandDatabase(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	return staff.ListManagers(ctx, db)
}

func listManagersCommand(ctx context.Context, stdout, stderr io.Writer,
	list func(context.Context) ([]staff.ManagerRef, error),
) int {
	ctx, cancel := context.WithTimeout(ctx, managerCommandTimeout)
	defer cancel()
	managers, err := list(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if managers == nil {
		managers = []staff.ManagerRef{}
	}
	if err := json.NewEncoder(stdout).Encode(managers); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// readPINReset parses the request. Its errors never quote the input, which
// holds the new PIN.
func readPINReset(stdin io.Reader) (pinResetInput, error) {
	invalid := errors.New("invalid PIN reset input")
	raw, err := io.ReadAll(io.LimitReader(stdin, maxPINResetInput+1))
	if err != nil || len(raw) > maxPINResetInput {
		return pinResetInput{}, invalid
	}
	var input pinResetInput
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return pinResetInput{}, invalid
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return pinResetInput{}, invalid
	}
	return input, nil
}

func resetManagerPINCommand(ctx context.Context, stdin io.Reader, stderr io.Writer,
	open func(context.Context) (*sql.DB, error),
) int {
	input, err := readPINReset(stdin)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	ctx, cancel := context.WithTimeout(ctx, managerCommandTimeout)
	defer cancel()
	db, err := open(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer func() { _ = db.Close() }()
	if err := staff.ResetManagerPIN(ctx, db, input.StaffID, input.PIN); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
