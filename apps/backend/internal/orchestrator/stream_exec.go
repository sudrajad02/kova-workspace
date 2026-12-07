package orchestrator

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"sync"
)

const maxCapturedOutputBytes = 512 * 1024

func runStreamingCommand(ctx context.Context, cmd *exec.Cmd, sink LogSink) (ExecResult, error) {
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return ExecResult{}, err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return ExecResult{}, err
	}

	if err := cmd.Start(); err != nil {
		return ExecResult{}, err
	}

	var (
		wg     sync.WaitGroup
		outBuf limitedBuffer
		errBuf limitedBuffer
	)
	outBuf.limit = maxCapturedOutputBytes
	errBuf.limit = maxCapturedOutputBytes

	scanPipe := func(stream string, r io.Reader, buf *limitedBuffer) {
		defer wg.Done()
		scanner := bufio.NewScanner(r)
		scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			buf.WriteLine(line)
			if sink != nil {
				sink(stream, line)
			}
		}
	}

	wg.Add(2)
	go scanPipe("stdout", stdoutPipe, &outBuf)
	go scanPipe("stderr", stderrPipe, &errBuf)

	wg.Wait()
	waitErr := cmd.Wait()

	res := ExecResult{
		ExitCode: 0,
		Stdout:   outBuf.String(),
		Stderr:   errBuf.String(),
	}

	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = 1
		}
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		// Return nil error when process ran and produced a concrete exit code so caller handles ExitCode cleanly.
		if errors.As(waitErr, &exitErr) {
			return res, nil
		}
		return res, waitErr
	}
	return res, nil
}

type limitedBuffer struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) WriteLine(line string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.buf.Len() >= b.limit {
		return
	}
	if b.buf.Len() > 0 {
		b.buf.WriteByte('\n')
	}
	remaining := b.limit - b.buf.Len()
	if len(line) > remaining {
		b.buf.WriteString(line[:remaining])
		return
	}
	b.buf.WriteString(line)
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
