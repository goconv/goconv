//go:build unix

package service

import (
	"context"
	"testing"
	"time"
)

func TestLocalCommandCancellationStopsChildHoldingOutput(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	result, err := NewLocalCommandRunner().Run(ctx, CommandSpec{
		Bin:  "sh",
		Args: []string{"-c", "sleep 4 & printf started; wait"},
	})
	if err == nil || string(result.Stdout) != "started" {
		t.Fatalf("result = %+v, error = %v", result, err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("cancelled converter took %s to exit", elapsed)
	}
}
