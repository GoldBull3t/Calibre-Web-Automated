package events

import (
	"bytes"
	"strings"
	"sync"
)

const maxLogLines = 150

// LogBuffer guarda em memória as últimas linhas de log do servidor para consulta na UI.
type LogBuffer struct {
	mu    sync.RWMutex
	lines []string
}

var defaultLogBuf = &LogBuffer{
	lines: make([]string, 0, maxLogLines),
}

// GetLogBuffer devolve o buffer global de logs em memória.
func GetLogBuffer() *LogBuffer {
	return defaultLogBuf
}

func (lb *LogBuffer) Write(p []byte) (int, error) {
	text := string(bytes.TrimRight(p, "\r\n"))
	if text == "" {
		return len(p), nil
	}
	parts := strings.Split(text, "\n")
	lb.mu.Lock()
	for _, line := range parts {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		if len(lb.lines) >= maxLogLines {
			copy(lb.lines, lb.lines[1:])
			lb.lines[len(lb.lines)-1] = line
		} else {
			lb.lines = append(lb.lines, line)
		}
	}
	lb.mu.Unlock()
	return len(p), nil
}

// Lines devolve uma cópia das linhas de log mais recentes.
func (lb *LogBuffer) Lines() []string {
	lb.mu.RLock()
	defer lb.mu.RUnlock()
	out := make([]string, len(lb.lines))
	copy(out, lb.lines)
	return out
}
