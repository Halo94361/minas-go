package app

import (
	"context"
	"errors"
	"testing"
)

func TestDeviceTaskControlValidationAndActiveCount(t *testing.T) {
	svc := &Services{}
	ctx := context.Background()

	cases := []struct {
		name string
		run  func() error
		code string
	}{
		{"empty ctrl ids", func() error { return svc.CtrlDeviceTasks(ctx, []string{" "}, "pause") }, "TASK_CTRL"},
		{"bad command", func() error { return svc.CtrlDeviceTasks(ctx, []string{"1"}, "restart") }, "TASK_CTRL"},
		{"empty history ids", func() error { return svc.DeleteDeviceTaskHistory(ctx, nil) }, "TASK_HISTORY"},
		{"bad clear status", func() error { return svc.ClearDeviceTaskHistory(ctx, "running") }, "TASK_HISTORY"},
	}
	for _, tc := range cases {
		err := tc.run()
		var appErr *AppError
		if !errors.As(err, &appErr) || appErr.Code != tc.code {
			t.Fatalf("%s: got %v, want AppError %s", tc.name, err, tc.code)
		}
	}

	// 参数校验通过后才进入配置读取。
	err := svc.CtrlDeviceTasks(ctx, []string{" 9 ", "9"}, "continue")
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "CONFIG" {
		t.Fatalf("valid ctrl should pass local validation: %v", err)
	}

	tasks := []FileTransferTask{
		{State: TransferStateRunning}, {State: TransferStatePending},
		{State: TransferStatePaused}, {State: TransferStateCompleted}, {State: TransferStateFailed},
	}
	if got := ActiveTransferCount(tasks); got != 2 {
		t.Fatalf("ActiveTransferCount = %d, want 2", got)
	}
}
