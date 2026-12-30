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
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/Ne0nd0g/merlin-cli/message"
	pb "github.com/Ne0nd0g/merlin-cli/rpc"
	wire "github.com/Ne0nd0g/merlin-message/jobs"
	engine "github.com/Ne0nd0g/merlin-message/transfer"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var stagingCancels sync.Map

// ParseTransferOptions preserves shellword-parsed paths and supports -- for a
// leading dash. The selected size is raw file bytes, never an encoded length.
func ParseTransferOptions(args []string, count int) ([]string, int64, error) {
	var paths []string
	var size int64
	seen := false
	options := true
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if options && arg == "--" {
			options = false
			continue
		}
		if options && (arg == "--chunk-size" || strings.HasPrefix(arg, "--chunk-size=")) {
			if seen {
				return nil, 0, fmt.Errorf("chunk size was specified twice")
			}
			seen = true
			value := strings.TrimPrefix(arg, "--chunk-size=")
			if arg == "--chunk-size" {
				i++
				if i >= len(args) {
					return nil, 0, fmt.Errorf("--chunk-size requires raw bytes")
				}
				value = args[i]
			}
			parsed, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return nil, 0, fmt.Errorf("invalid chunk size")
			}
			if err = wire.ValidateChunkSize(parsed); err != nil {
				return nil, 0, err
			}
			size = parsed
			continue
		}
		if options && strings.HasPrefix(arg, "-") {
			return nil, 0, fmt.Errorf("unknown option %s; use -- before paths beginning with -", arg)
		}
		paths = append(paths, arg)
	}
	if len(paths) != count {
		return nil, 0, fmt.Errorf("expected %d path arguments, got %d", count, len(paths))
	}
	return paths, size, nil
}

func (s *Service) transferPreflight(ctx context.Context) (*pb.TransferSupport, error) {
	support, err := s.merlinClient.TransferCapabilities(ctx, &emptypb.Empty{})
	if status.Code(err) == codes.Unimplemented {
		return nil, fmt.Errorf("file transfer upgrade required: this server does not support bounded transfers")
	}
	if err != nil {
		return nil, err
	}
	if support.Protocol != wire.TransferProtocol {
		return nil, fmt.Errorf("file transfer upgrade required: unsupported server protocol")
	}
	return support, nil
}

// UploadFile admits metadata and returns the job ID while staging runs in a
// cancellable background operation. No whole-file allocation enters the TUI.
func UploadFile(id uuid.UUID, source, destination string, chunk int64) *message.UserMessage {
	ctx, cancel := context.WithCancel(context.Background())
	support, err := service.transferPreflight(ctx)
	if err != nil {
		cancel()
		return message.NewErrorMessage(err)
	}
	if chunk == 0 {
		chunk = support.DefaultChunkSize
	}
	if err = wire.ValidateChunkSize(chunk); err != nil {
		cancel()
		return message.NewErrorMessage(err)
	}
	info, err := os.Stat(source)
	if err != nil {
		cancel()
		return message.NewErrorMessage(err)
	}
	size := int64(-1)
	if info.Mode().IsRegular() && info.Size() > 0 {
		size = info.Size()
	}
	admitted, err := service.merlinClient.BeginUpload(ctx, &pb.TransferRequest{AgentId: id.String(), Source: source, Destination: destination, ChunkSize: chunk, TotalSize: size})
	if err != nil {
		cancel()
		return message.NewErrorMessage(err)
	}
	stagingCancels.Store(admitted.JobId, cancel)
	go func() {
		defer cancel()
		defer stagingCancels.Delete(admitted.JobId)
		err := service.stageFile(ctx, admitted, source)
		if err != nil {
			service.messageRepo.Add(message.NewErrorMessage(fmt.Errorf("upload %s staging failed: %w", admitted.JobId, err)))

		}
	}()
	return message.NewUserMessage(message.Success, fmt.Sprintf("Created transfer %s; upload staging runs in the background", admitted.JobId))
}

func (s *Service) stageFile(ctx context.Context, admitted *pb.TransferStatus, path string) (err error) {
	stream, err := s.merlinClient.UploadContent(ctx)
	if err != nil {
		return err
	}
	if err = stream.Send(&pb.TransferContent{JobId: admitted.JobId}); err != nil {
		return err
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	current := admitted
	for !current.StagingGranted {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
		current, err = s.merlinClient.GetTransfer(ctx, &pb.ID{Id: admitted.JobId})
		if err != nil {
			return err
		}
		if current.State == "Canceled" || current.State == "Failed" {
			return fmt.Errorf("%s: %s", current.State, current.Error)
		}
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	cache = filepath.Join(cache, "merlin", "file-transfers")
	if err = os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	source, size, err := engine.OpenSource(ctx, path, cache)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := source.Close(); closeErr != nil {
			err = fmt.Errorf("%v; source cleanup: %w", err, closeErr)
		}
	}()
	if err = stream.Send(&pb.TransferContent{JobId: admitted.JobId, Begin: true, TotalSize: size}); err != nil {
		return err
	}
	if err = wire.ValidateChunkSize(admitted.ChunkSize); err != nil {
		return err
	}
	buffer := make([]byte, int(admitted.ChunkSize))
	hash := sha256.New()
	var offset int64
	for offset < size {
		want := int64(len(buffer))
		if remaining := size - offset; remaining < want {
			want = remaining
		}
		n, readErr := io.ReadFull(source, buffer[:int(want)])
		if readErr != nil {
			return readErr
		}
		_, _ = hash.Write(buffer[:n])
		if err = stream.Send(&pb.TransferContent{JobId: admitted.JobId, Offset: offset, Data: buffer[:n]}); err != nil {
			return err
		}
		offset += int64(n)
		// SendMsg retains ownership of its message; never mutate the sent data.
		if offset < size {
			buffer = make([]byte, int(admitted.ChunkSize))
		}
	}
	var tail [1]byte
	n, readErr := source.Read(tail[:])
	if n != 0 || readErr != io.EOF {
		return fmt.Errorf("source length changed")
	}
	if err = source.Verify(); err != nil {
		return err
	}
	if err = stream.Send(&pb.TransferContent{JobId: admitted.JobId, Offset: offset, Finish: true, Digest: hash.Sum(nil)}); err != nil {
		return err
	}
	_, err = stream.CloseAndRecv()
	return err
}

// DownloadFile starts delivery to the existing server download directory.
func DownloadFile(id uuid.UUID, source string, chunk int64) *message.UserMessage {
	if _, err := service.transferPreflight(context.Background()); err != nil {
		return message.NewErrorMessage(err)
	}
	started, err := service.merlinClient.StartDownload(context.Background(), &pb.TransferRequest{AgentId: id.String(), Source: source, ChunkSize: chunk, TotalSize: -1})
	if err != nil {
		return message.NewErrorMessage(err)
	}
	return message.NewUserMessage(message.Success, fmt.Sprintf("Created transfer %s; destination %s", started.JobId, started.Destination))
}

// TransferDetail reads or cancels a transfer using the same job identifier.
func TransferDetail(id string, cancel bool) *message.UserMessage {
	var result *pb.TransferStatus
	var err error
	if cancel {
		result, err = service.merlinClient.CancelTransfer(context.Background(), &pb.ID{Id: id})
		if local, ok := stagingCancels.Load(id); ok {
			local.(context.CancelFunc)()
		}
	} else {
		result, err = service.merlinClient.GetTransfer(context.Background(), &pb.ID{Id: id})
	}
	if err != nil {
		return message.NewErrorMessage(err)
	}
	return message.NewUserMessage(message.Info, formatTransfer(result))
}

// Transfers lists the current Agent's transfers or all transfers in the main menu.
func Transfers(agentID uuid.UUID) *message.UserMessage {
	id := ""
	if agentID != uuid.Nil {
		id = agentID.String()
	}
	rows, err := service.merlinClient.ListTransfers(context.Background(), &pb.ID{Id: id})
	if err != nil {
		return message.NewErrorMessage(err)
	}
	var out strings.Builder
	for _, row := range rows.Transfers {
		fmt.Fprintf(&out, "%s  %s  %s  %d confirmed bytes\n", row.JobId, row.Direction, row.State, row.ConfirmedBytes)
	}
	if len(rows.Transfers) == 0 {
		out.WriteString("No file transfers")
	}
	return message.NewUserMessage(message.Info, out.String())
}

func formatTransfer(t *pb.TransferStatus) string {
	total, chunks, percent := "unknown", "unknown", "unknown"
	if t.TotalBytes >= 0 {
		total = strconv.FormatInt(t.TotalBytes, 10)
		chunks = strconv.FormatInt(t.TotalChunks, 10)
		p := float64(0)
		if t.TotalBytes > 0 {
			p = 100 * float64(t.ConfirmedBytes) / float64(t.TotalBytes)
		} else if t.State == "Complete" {
			p = 100
		}
		percent = fmt.Sprintf("%.1f%%", p)
	}
	return fmt.Sprintf("Transfer %s (%s)\n%s -> %s\nState: %s\nChunk size: %d raw bytes\nConfirmed: %d/%s bytes, %d/%s chunks (%s)\nStaged: %d bytes\nLast confirmation: %s\nError: %s\nCleanup: %s", t.JobId, t.Direction, t.Source, t.Destination, t.State, t.ChunkSize, t.ConfirmedBytes, total, t.ConfirmedChunks, chunks, percent, t.StagedBytes, t.LastConfirmation, t.Error, t.CleanupError)
}
