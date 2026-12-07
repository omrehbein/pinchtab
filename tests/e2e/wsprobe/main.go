package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
)

const (
	deadline     = 8 * time.Second
	closeNormal  = ws.StatusNormalClosure
	clientReason = "client-done"
	serverReason = "server-done"
)

var (
	textPayload   = []byte("wsprobe-text-ordinary")
	binaryPayload = []byte{0, 1, 2, 0xff, 0, 128, 42}
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "wsprobe:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "serve" {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "ok\n")
		})
		mux.HandleFunc("GET /metrics", serveMetrics)
		return (&http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: deadline}).ListenAndServe()
	}
	if len(args) == 3 && args[0] == "probe" {
		switch args[2] {
		case "echo", "client-close", "server-close", "screencast":
			return probe(args[1], args[2])
		}
	}
	if len(args) == 6 && args[0] == "probe" && args[2] == "screencast-server-close" && args[3] != "" && args[4] != "" && args[5] != "" {
		return probe(args[1], args[2], args[3:]...)
	}
	return errors.New("usage: wsprobe serve | wsprobe probe <ws(s)://url> <echo|client-close|server-close|screencast> | wsprobe probe <ws(s)://url> screencast-server-close <http(s)://target/close> <token> <tabId>")
}

// Close payloads carry an actual status code followed by a UTF-8 reason.
func closePayload(reason string) []byte {
	payload := make([]byte, 2+len(reason))
	binary.BigEndian.PutUint16(payload, uint16(closeNormal))
	copy(payload[2:], reason)
	return payload
}

func serveMetrics(w http.ResponseWriter, r *http.Request) {
	conn, rw, _, err := ws.UpgradeHTTP(r, w)
	if err != nil {
		return
	}
	defer conn.Close()
	var reader io.Reader = conn
	if rw != nil {
		reader = rw.Reader
	}
	if err := conn.SetDeadline(time.Now().Add(deadline)); err != nil {
		return
	}
	for {
		frame, err := readFrame(reader, conn, ws.StateServerSide)
		if err != nil {
			return
		}
		switch frame.Header.OpCode {
		case ws.OpText:
			if bytes.Equal(frame.Payload, []byte("server-close")) {
				if wsutil.WriteServerMessage(conn, ws.OpClose, closePayload(serverReason)) != nil {
					return
				}
				ack, err := readFrame(reader, conn, ws.StateServerSide)
				if err != nil || verifyClose(ack, closeNormal, serverReason) != nil {
					return
				}
				return
			}
			fallthrough
		case ws.OpBinary:
			if err := wsutil.WriteServerMessage(conn, frame.Header.OpCode, frame.Payload); err != nil {
				return
			}
		case ws.OpClose:
			if verifyClose(frame, closeNormal, clientReason) != nil {
				return
			}
			_ = wsutil.WriteServerMessage(conn, ws.OpClose, frame.Payload)
			return
		default:
			return
		}
	}
}

func probe(endpoint, mode string, closeArgs ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	var rejected int
	dialer := ws.Dialer{OnStatusError: func(status int, _ []byte, _ io.Reader) { rejected = status }}
	if token := os.Getenv("WSPROBE_TOKEN"); token != "" {
		dialer.Header = ws.HandshakeHeaderHTTP(http.Header{"Authorization": []string{"Bearer " + token}})
	}
	conn, buffered, handshake, err := dialer.Dial(ctx, endpoint)
	if err != nil {
		if rejected != 0 {
			return fmt.Errorf("upgrade rejected: HTTP %d: %w", rejected, err)
		}
		return fmt.Errorf("upgrade failed: %w", err)
	}
	defer conn.Close()
	var reader io.Reader = conn
	if buffered != nil {
		reader = buffered
	}
	if handshake.Protocol != "" || len(handshake.Extensions) != 0 {
		return fmt.Errorf("unexpected negotiated protocol/extensions: %q/%d", handshake.Protocol, len(handshake.Extensions))
	}
	if err := conn.SetDeadline(time.Now().Add(deadline)); err != nil {
		return fmt.Errorf("set probe deadline: %w", err)
	}
	if mode == "screencast" || mode == "screencast-server-close" {
		frame, err := readFrame(reader, conn, ws.StateClientSide)
		if err != nil {
			return fmt.Errorf("screencast first frame: %w", err)
		}
		if frame.Header.OpCode != ws.OpBinary || len(frame.Payload) == 0 {
			return fmt.Errorf("screencast frame: got opcode=%v bytes=%d, want nonempty binary", frame.Header.OpCode, len(frame.Payload))
		}
		if mode == "screencast-server-close" {
			return screencastServerClose(ctx, conn, reader, closeArgs[0], closeArgs[1], closeArgs[2])
		}
		return clientClose(conn, reader)
	}
	if mode == "echo" {
		for _, sample := range []struct {
			op   ws.OpCode
			body []byte
		}{
			{ws.OpText, textPayload}, {ws.OpBinary, binaryPayload},
		} {
			if err := wsutil.WriteClientMessage(conn, sample.op, sample.body); err != nil {
				return fmt.Errorf("send %v frame: %w", sample.op, err)
			}
			frame, err := readFrame(reader, conn, ws.StateClientSide)
			if err != nil {
				return fmt.Errorf("receive %v echo: %w", sample.op, err)
			}
			if frame.Header.OpCode != sample.op || !bytes.Equal(frame.Payload, sample.body) {
				return fmt.Errorf("echo mismatch: got opcode=%v payload=%x, want opcode=%v payload=%x", frame.Header.OpCode, frame.Payload, sample.op, sample.body)
			}
		}
	}
	if mode != "server-close" {
		return clientClose(conn, reader)
	}
	if err := wsutil.WriteClientMessage(conn, ws.OpText, []byte("server-close")); err != nil {
		return fmt.Errorf("request server Close: %w", err)
	}
	frame, err := readFrame(reader, conn, ws.StateClientSide)
	if err != nil {
		return fmt.Errorf("receive server Close: %w", err)
	}
	if err := verifyClose(frame, closeNormal, serverReason); err != nil {
		return fmt.Errorf("server Close: %w", err)
	}
	if err := wsutil.WriteClientMessage(conn, ws.OpClose, frame.Payload); err != nil {
		return fmt.Errorf("ack server Close: %w", err)
	}
	return nil
}

func screencastServerClose(ctx context.Context, conn net.Conn, reader io.Reader, target, token, tabID string) error {
	body, err := json.Marshal(map[string]string{"tabId": tabID})
	if err != nil {
		return fmt.Errorf("encode task-owned tab close: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create task-owned tab close: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: deadline, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	// Read concurrently so an HTTP response cannot delay the one-second Close ack.
	closed := make(chan error, 1)
	go func() {
		response, err := client.Do(req)
		if err != nil {
			closed <- fmt.Errorf("close task-owned tab: %w", err)
			return
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK {
			closed <- fmt.Errorf("close task-owned tab: HTTP %d", response.StatusCode)
			return
		}
		closed <- nil
	}()
	for {
		frame, err := readFrame(reader, conn, ws.StateClientSide)
		if err != nil {
			return fmt.Errorf("receive screencast server Close: %w", err)
		}
		// Frames queued before the tab closed may precede its Close control frame.
		if frame.Header.OpCode == ws.OpBinary {
			continue
		}
		if err := verifyClose(frame, ws.StatusGoingAway, "tab-closed"); err != nil {
			return fmt.Errorf("screencast server Close: %w", err)
		}
		if err := wsutil.WriteClientMessage(conn, ws.OpClose, frame.Payload); err != nil {
			return fmt.Errorf("ack screencast server Close: %w", err)
		}
		var trailing [1]byte
		n, err := io.ReadFull(reader, trailing[:])
		if n != 0 || err != io.EOF {
			return fmt.Errorf("after screencast Close ack: got bytes=%d error=%v, want EOF", n, err)
		}
		return <-closed
	}
}

func clientClose(conn net.Conn, reader io.Reader) error {
	if err := wsutil.WriteClientMessage(conn, ws.OpClose, closePayload(clientReason)); err != nil {
		return fmt.Errorf("send client Close: %w", err)
	}
	frame, err := readFrame(reader, conn, ws.StateClientSide)
	if err != nil {
		return fmt.Errorf("receive client Close ack: %w", err)
	}
	if err := verifyClose(frame, closeNormal, clientReason); err != nil {
		return fmt.Errorf("client Close ack: %w", err)
	}
	return nil
}

func verifyClose(frame ws.Frame, expectedCode ws.StatusCode, reason string) error {
	if frame.Header.OpCode != ws.OpClose {
		return fmt.Errorf("got opcode=%v, want Close", frame.Header.OpCode)
	}
	if len(frame.Payload) < 2 || len(frame.Payload) > 125 {
		return fmt.Errorf("invalid Close payload length=%d", len(frame.Payload))
	}
	code, actual := ws.ParseCloseFrameData(frame.Payload)
	if err := ws.CheckCloseFrameData(code, actual); err != nil {
		return fmt.Errorf("invalid Close code/reason: %w", err)
	}
	if code != expectedCode || actual != reason {
		return fmt.Errorf("got code=%d reason=%q, want code=%d reason=%q", code, actual, expectedCode, reason)
	}
	return nil
}

// Use raw frames: wsutil.ReadData consumes Close and replies automatically,
// hiding the peer's code/reason and making Close/ack fidelity unobservable.
func readFrame(reader io.Reader, conn net.Conn, side ws.State) (ws.Frame, error) {
	for {
		header, err := ws.ReadHeader(reader)
		if err != nil {
			return ws.Frame{}, err
		}
		if err := ws.CheckHeader(header, side); err != nil {
			return ws.Frame{}, err
		}
		if header.Length > 1<<20 {
			return ws.Frame{}, fmt.Errorf("frame too large: %d bytes", header.Length)
		}
		frame := ws.Frame{Header: header, Payload: make([]byte, int(header.Length))}
		if _, err := io.ReadFull(reader, frame.Payload); err != nil {
			return ws.Frame{}, err
		}
		if header.Masked {
			frame = ws.UnmaskFrameInPlace(frame)
		}
		if header.OpCode == ws.OpPing {
			if side.ClientSide() {
				err = wsutil.WriteClientMessage(conn, ws.OpPong, frame.Payload)
			} else {
				err = wsutil.WriteServerMessage(conn, ws.OpPong, frame.Payload)
			}
			if err != nil {
				return ws.Frame{}, fmt.Errorf("reply Pong: %w", err)
			}
			continue
		}
		if header.OpCode == ws.OpPong {
			continue
		}
		if !header.Fin || header.OpCode == ws.OpContinuation {
			return ws.Frame{}, errors.New("fragmented frames are not supported by wsprobe")
		}
		return frame, nil
	}
}
