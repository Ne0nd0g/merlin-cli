/*
Merlin is a post-exploitation command and control framework.

This file is part of Merlin.
Copyright (C) 2024 Russel Van Tuyl

Merlin is free software: you can redistribute it and/or modify
it under the terms of the GNU General Public License as published by
the Free Software Foundation, either version 3 of the License, or
any later version.

Merlin is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU General Public License for more details.

You should have received a copy of the GNU General Public License
along with Merlin.  If not, see <http://www.gnu.org/licenses/>.
*/

package rpc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pb "github.com/Ne0nd0g/merlin-cli/rpc"
	wire "github.com/Ne0nd0g/merlin-message/jobs"
	"github.com/google/uuid"
	"github.com/mattn/go-shellwords"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"
)

// transferProbe records the real CLI stream at an authenticated TLS gRPC
// boundary. Agent delivery and server admission are stand-ins in this test.
type transferProbe struct {
	pb.UnimplementedMerlinServer
	grant     chan struct{}
	header    chan struct{}
	finished  chan error
	path      string
	id        string
	admitted  atomic.Int64
	canceled  atomic.Bool
	supported bool
}

func (p *transferProbe) TransferCapabilities(context.Context, *emptypb.Empty) (*pb.TransferSupport, error) {
	if !p.supported {
		return nil, status.Error(codes.Unimplemented, "fixture old server")
	}
	return &pb.TransferSupport{Protocol: wire.TransferProtocol, DefaultChunkSize: 1024, MinChunkSize: 1024, MaxChunkSize: wire.MaxChunkSize}, nil
}
func (p *transferProbe) BeginUpload(_ context.Context, r *pb.TransferRequest) (*pb.TransferStatus, error) {
	p.admitted.Add(1)
	return &pb.TransferStatus{JobId: p.id, State: "Queued", ChunkSize: r.ChunkSize, TotalBytes: r.TotalSize}, nil
}
func (p *transferProbe) GetTransfer(context.Context, *pb.ID) (*pb.TransferStatus, error) {
	state := "Queued"
	granted := false
	select {
	case <-p.grant:
		state = "Staging"
		granted = true
	default:
	}
	if p.canceled.Load() {
		state = "Canceled"
	}
	return &pb.TransferStatus{JobId: p.id, State: state, StagingGranted: granted, ChunkSize: 1024}, nil
}
func (p *transferProbe) CancelTransfer(context.Context, *pb.ID) (*pb.TransferStatus, error) {
	p.canceled.Store(true)
	return &pb.TransferStatus{JobId: p.id, State: "Canceled", ChunkSize: 1024}, nil
}
func (p *transferProbe) UploadContent(stream pb.Merlin_UploadContentServer) (err error) {
	defer func() { p.finished <- err }()
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	if first.JobId != p.id || len(first.Data) != 0 {
		return fmt.Errorf("invalid admission header")
	}
	close(p.header)
	file, err := os.Create(p.path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	var offset int64
	var size int64 = -1
	for {
		frame, err := stream.Recv()
		if err != nil {
			return err
		}
		if frame.JobId != p.id {
			return fmt.Errorf("stream job changed")
		}
		if frame.Begin {
			size = frame.TotalSize
			continue
		}
		if frame.Offset != offset {
			return fmt.Errorf("stream offset mismatch")
		}
		if frame.Finish {
			if size != offset || !bytes.Equal(frame.Digest, hash.Sum(nil)) {
				return fmt.Errorf("stream length/digest mismatch")
			}
			if _, err = stream.Recv(); err != io.EOF {
				return fmt.Errorf("missing stream close")
			}
			if err = file.Close(); err != nil {
				return err
			}
			return stream.SendAndClose(&pb.TransferStatus{JobId: p.id, State: "Ready", ChunkSize: 1024})
		}
		if len(frame.Data) == 0 || len(frame.Data) > 1024 {
			return fmt.Errorf("unbounded or empty data frame")
		}
		if _, err = file.Write(frame.Data); err != nil {
			return err
		}
		_, _ = hash.Write(frame.Data)
		offset += int64(len(frame.Data))
	}
}
func transferFixture(t *testing.T, supported bool) *transferProbe {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p := &transferProbe{grant: make(chan struct{}), header: make(chan struct{}), finished: make(chan error, 1), path: filepath.Join(t.TempDir(), "streamed"), id: uuid.NewString(), supported: supported}
	secret := uuid.NewString()
	check := func(ctx context.Context) error {
		md, _ := metadata.FromIncomingContext(ctx)
		v := md.Get("authorization")
		if len(v) != 1 || v[0] != secret {
			return status.Error(codes.Unauthenticated, "missing authentication")
		}
		return nil
	}
	cert := testTLSCert(t)
	server := grpc.NewServer(grpc.Creds(credentials.NewServerTLSFromCert(&cert)), grpc.UnaryInterceptor(func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if err := check(ctx); err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}), grpc.StreamInterceptor(func(srv any, stream grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if err := check(stream.Context()); err != nil {
			return err
		}
		return handler(srv, stream)
	}))
	listener := bufconn.Listen(64 << 10)
	pb.RegisterMerlinServer(server, p)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	saved := service
	service = &Service{password: secret, messageRepo: withMemoryMessageRepository()}
	conn, err := grpc.NewClient("passthrough:///file-transfer-fixture", grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }), grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{InsecureSkipVerify: true})), grpc.WithUnaryInterceptor(service.authenticate), grpc.WithStreamInterceptor(service.authenticateStream)) // test-only self-signed TLS
	if err != nil {
		t.Fatal(err)
	}
	service.merlinClient = pb.NewMerlinClient(conn)
	t.Cleanup(func() { _ = conn.Close(); service = saved })
	return p
}
func waitStaging(t *testing.T, id string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := stagingCancels.Load(id); !ok {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("background staging did not terminate")
}
func TestUploadStagesAsynchronouslyThroughAuthenticatedStream(t *testing.T) {
	for _, size := range []int{0, 1, 1023, 1024, 1025, 8193} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			p := transferFixture(t, true)
			source := filepath.Join(t.TempDir(), "source with spaces")
			data := make([]byte, size)
			for i := range data {
				data[i] = byte(i * 37)
			}
			if err := os.WriteFile(source, data, 0600); err != nil {
				t.Fatal(err)
			}
			result := UploadFile(uuid.New(), source, "destination with spaces", 0)
			if result.Error() || !strings.Contains(result.Message(), p.id) {
				t.Fatal(result.Message())
			}
			select {
			case <-p.header:
			case <-time.After(3 * time.Second):
				t.Fatal("stream was not attached after admission")
			}
			// The TUI call already returned while staging still waits for its slot.
			if _, ok := stagingCancels.Load(p.id); !ok {
				t.Fatal("staging did not wait for grant")
			}
			close(p.grant)
			select {
			case err := <-p.finished:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("stream did not complete")
			}
			waitStaging(t, p.id)
			got, err := os.ReadFile(p.path)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatal("streamed destination differs", err)
			}
		})
	}
}
func TestQueuedUploadCancellationStopsBackgroundStream(t *testing.T) {
	p := transferFixture(t, true)
	source := filepath.Join(t.TempDir(), "source")
	_ = os.WriteFile(source, []byte("fixture"), 0600)
	if result := UploadFile(uuid.New(), source, "destination", 1024); result.Error() {
		t.Fatal(result.Message())
	}
	select {
	case <-p.header:
	case <-time.After(3 * time.Second):
		t.Fatal("stream missing")
	}
	if result := TransferDetail(p.id, true); result.Error() || !strings.Contains(result.Message(), "Canceled") {
		t.Fatal(result.Message())
	}
	waitStaging(t, p.id)
	select {
	case err := <-p.finished:
		if status.Code(err) != codes.Canceled {
			t.Fatal("stream was not canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled stream survived")
	}
}
func TestUnsupportedServerRejectsBeforeSourceOpen(t *testing.T) {
	p := transferFixture(t, false)
	result := UploadFile(uuid.New(), filepath.Join(t.TempDir(), "does-not-exist"), "destination", 0)
	if !result.Error() || !strings.Contains(result.Message(), "upgrade required") || p.admitted.Load() != 0 {
		t.Fatal(result.Message())
	}
}
func TestTransferParsingAndProgress(t *testing.T) {
	args, err := shellwords.Parse(`"source with spaces" --chunk-size=65536 -- "-destination"`)
	if err != nil {
		t.Fatal(err)
	}
	paths, size, err := ParseTransferOptions(args, 2)
	if err != nil || size != 65536 || paths[0] != "source with spaces" || paths[1] != "-destination" {
		t.Fatal(paths, size, err)
	}
	for _, args := range [][]string{{"--chunk-size", "0", "a", "b"}, {"--chunk-size", "1048577", "a", "b"}, {"--chunk-size", "1024", "--chunk-size", "1024", "a", "b"}, {"--chunk-size"}, {"-source", "b"}} {
		if _, _, err := ParseTransferOptions(args, 2); err == nil {
			t.Fatal("invalid options accepted", args)
		}
	}
	unknown := formatTransfer(&pb.TransferStatus{TotalBytes: -1})
	if !strings.Contains(unknown, "unknown") {
		t.Fatal("unknown total concealed")
	}
	zero := formatTransfer(&pb.TransferStatus{TotalBytes: 0, State: "Transferring"})
	if strings.Contains(zero, "100.0%") || strings.Contains(zero, "NaN") {
		t.Fatal("zero bytes implied completion")
	}
	complete := formatTransfer(&pb.TransferStatus{TotalBytes: 0, State: "Complete"})
	if !strings.Contains(complete, "100.0%") {
		t.Fatal("zero-byte completion missing")
	}
}
