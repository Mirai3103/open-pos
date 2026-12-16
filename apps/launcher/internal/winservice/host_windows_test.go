//go:build windows

package winservice

import (
	"errors"
	"testing"
	"time"

	"golang.org/x/sys/windows/svc"
)

func TestMapToSVCStatus(t *testing.T) {
	cases := []struct {
		name string
		in   HostStatus
		want svc.Status
	}{
		{
			name: "StartPending preserves CheckPoint and WaitHint",
			in:   HostStatus{State: StateStartPending, CheckPoint: 3, WaitHint: 35 * time.Second},
			want: svc.Status{State: svc.StartPending, CheckPoint: 3, WaitHint: 35000},
		},
		{
			name: "Running zeroes CheckPoint and WaitHint",
			in:   HostStatus{State: StateRunning, CheckPoint: 4, WaitHint: 35 * time.Second},
			want: svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown, CheckPoint: 0, WaitHint: 0},
		},
		{
			name: "StopPending preserves CheckPoint and WaitHint",
			in:   HostStatus{State: StateStopPending, CheckPoint: 5, WaitHint: 30 * time.Second},
			want: svc.Status{State: svc.StopPending, CheckPoint: 5, WaitHint: 30000},
		},
		{
			name: "Stopped zeroes CheckPoint and WaitHint",
			in:   HostStatus{State: StateStopped, CheckPoint: 6, WaitHint: 10 * time.Second},
			want: svc.Status{State: svc.Stopped, CheckPoint: 0, WaitHint: 0},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mapToSVCStatus(tc.in)
			if got != tc.want {
				t.Fatalf("mapToSVCStatus(%+v) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestWindowsServiceHandler_Execute(t *testing.T) {
	t.Run("normal stop zeroes Running CheckPoint/WaitHint and omits svc.Stopped", func(t *testing.T) {
		proc := &fakeManagedProc{exitCh: make(chan error, 1)}
		h := &windowsServiceHandler{proc: proc}
		reqs := make(chan svc.ChangeRequest, 2)
		changes := make(chan svc.Status, 16)

		type res struct {
			specEC bool
			code   uint32
		}
		done := make(chan res, 1)
		go func() {
			specEC, code := h.Execute(nil, reqs, changes)
			done <- res{specEC: specEC, code: code}
		}()

		var seen []svc.Status
		gotRunning := false
		for !gotRunning {
			st := <-changes
			seen = append(seen, st)
			if st.State == svc.Running {
				gotRunning = true
				if st.CheckPoint != 0 || st.WaitHint != 0 {
					t.Fatalf("svc.Running must have CheckPoint=0, WaitHint=0, got %+v", st)
				}
				if st.Accepts != (svc.AcceptStop | svc.AcceptShutdown) {
					t.Fatalf("svc.Running Accepts = %v, want AcceptStop|AcceptShutdown", st.Accepts)
				}
			}
		}

		reqs <- svc.ChangeRequest{Cmd: svc.Stop}
		close(reqs)

		r := <-done
		if r.specEC || r.code != 0 {
			t.Fatalf("Execute returned (%v, %d), want (false, 0)", r.specEC, r.code)
		}

		for len(changes) > 0 {
			seen = append(seen, <-changes)
		}
		for _, st := range seen {
			if st.State == svc.Stopped {
				t.Fatalf("Execute must not send svc.Stopped on changes channel; got %+v", seen)
			}
		}
	})

	t.Run("unexpected child exit returns (true, 1) without sending svc.Stopped", func(t *testing.T) {
		proc := &fakeManagedProc{exitCh: make(chan error, 1)}
		h := &windowsServiceHandler{proc: proc}
		reqs := make(chan svc.ChangeRequest)
		changes := make(chan svc.Status, 16)

		type res struct {
			specEC bool
			code   uint32
		}
		done := make(chan res, 1)
		go func() {
			specEC, code := h.Execute(nil, reqs, changes)
			done <- res{specEC: specEC, code: code}
		}()

		var seen []svc.Status
		for {
			st := <-changes
			seen = append(seen, st)
			if st.State == svc.Running {
				break
			}
		}

		proc.exitCh <- errors.New("boom")
		r := <-done
		close(reqs)

		if !r.specEC || r.code != 1 {
			t.Fatalf("Execute returned (%v, %d), want (true, 1)", r.specEC, r.code)
		}
		for len(changes) > 0 {
			seen = append(seen, <-changes)
		}
		for _, st := range seen {
			if st.State == svc.Stopped {
				t.Fatalf("Execute must not send svc.Stopped on changes channel; got %+v", seen)
			}
		}
	})

	t.Run("startup failure returns (true, 1) without sending svc.Stopped", func(t *testing.T) {
		proc := &fakeManagedProc{startErr: errors.New("start failed")}
		h := &windowsServiceHandler{proc: proc}
		reqs := make(chan svc.ChangeRequest)
		changes := make(chan svc.Status, 16)

		specEC, code := h.Execute(nil, reqs, changes)
		close(reqs)

		if !specEC || code != 1 {
			t.Fatalf("Execute returned (%v, %d), want (true, 1)", specEC, code)
		}
		for len(changes) > 0 {
			st := <-changes
			if st.State == svc.Stopped {
				t.Fatalf("Execute must not send svc.Stopped on changes channel; got %+v", st)
			}
		}
	})
}
