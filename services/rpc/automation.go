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
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU General Public License for more details.

You should have received a copy of the GNU General Public License
along with Merlin. If not, see <http://www.gnu.org/licenses/>.
*/

package rpc

import (
	"context"
	"fmt"
	"time"

	pb "github.com/Ne0nd0g/merlin-cli/rpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

// CreateAutomationToken issues a scoped token through the password connection.
func CreateAutomationToken(label string, scopes, callbacks, listeners []string, expires time.Time) (*pb.TokenCreated, error) {
	return service.merlinClient.CreateAutomationToken(context.Background(), &pb.TokenCreateRequest{
		Label: label, Scopes: scopes, CallbackIds: callbacks, ListenerIds: listeners, ExpiresUnix: expires.Unix(),
	})
}

// ListAutomationTokens returns only labels, grants, resource IDs and lifecycle metadata.
func ListAutomationTokens() (*pb.TokenList, error) {
	return service.merlinClient.ListAutomationTokens(context.Background(), &emptypb.Empty{})
}

// RevokeAutomationToken disables a token by its public ID.
func RevokeAutomationToken(id string) error {
	_, err := service.merlinClient.RevokeAutomationToken(context.Background(), &pb.ID{Id: id})
	return err
}

// ReadJobResult retrieves all bounded chunks of one password-authorized job result.
func ReadJobResult(id, channel string) (string, string, error) {
	var output []byte
	var offset uint64
	for {
		chunk, err := service.merlinClient.GetJobResult(context.Background(), &pb.JobResultRequest{JobId: id, Channel: channel, Offset: offset, MaxBytes: 256 << 10})
		if err != nil {
			return "", "", err
		}
		if chunk.State != "complete" {
			return "", chunk.State, fmt.Errorf("job result %s: %s", chunk.State, chunk.UnavailableReason)
		}
		output = append(output, chunk.Data...)
		if chunk.Finished {
			return string(output), chunk.State, nil
		}
		if chunk.NextOffset <= offset {
			return "", chunk.State, fmt.Errorf("job result did not advance")
		}
		offset = chunk.NextOffset
	}
}
