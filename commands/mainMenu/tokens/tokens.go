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

// Package tokens implements password-only automation token management.
package tokens

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/chzyer/readline"
	"github.com/google/uuid"
	"github.com/mattn/go-shellwords"

	"github.com/Ne0nd0g/merlin-cli/commands"
	"github.com/Ne0nd0g/merlin-cli/entity/help"
	"github.com/Ne0nd0g/merlin-cli/entity/menu"
	"github.com/Ne0nd0g/merlin-cli/entity/os"
	"github.com/Ne0nd0g/merlin-cli/message"
	"github.com/Ne0nd0g/merlin-cli/services/rpc"
)

// Command manages automation credentials from the operator's password session.
type Command struct{ help help.Help }

// NewCommand registers the tokens command in the main menu.
func NewCommand() *Command {
	return &Command{help: help.NewHelp(
		"Create, list or revoke scoped automation tokens",
		"Merlin» tokens create codex jobs.read,job_results.read --days 30",
		"The new secret is shown once and never added to Merlin's CLI log.",
		"tokens create <label> <scope,...> [--days 1..365] [--callbacks id,...] [--listeners id,...] | tokens list | tokens revoke <id>")}
}

// Completer offers the token subcommands.
func (c *Command) Completer(menu.Menu, uuid.UUID) readline.PrefixCompleterInterface {
	return readline.PcItem("tokens", readline.PcItem("create"), readline.PcItem("list"), readline.PcItem("revoke"))
}

// Do performs a password-authenticated token management operation.
func (c *Command) Do(_ menu.Menu, _ uuid.UUID, arguments string) (response commands.Response) {
	args, err := shellwords.Parse(arguments)
	if err != nil {
		response.Message = message.NewErrorMessage(err)
		return
	}
	if len(args) < 2 || args[1] == "help" || args[1] == "--help" {
		response.Message = message.NewUserMessage(message.Info, c.help.Usage())
		return
	}
	switch args[1] {
	case "create":
		if len(args) < 4 {
			response.Message = message.NewUserMessage(message.Info, c.help.Usage())
			return
		}
		days := 30
		var callbacks, listeners []string
		for i := 4; i < len(args); i += 2 {
			if i+1 >= len(args) {
				response.Message = message.NewErrorMessage(fmt.Errorf("option %s needs a value", args[i]))
				return
			}
			switch args[i] {
			case "--days":
				days, err = strconv.Atoi(args[i+1])
				if err != nil || days < 1 || days > 365 {
					response.Message = message.NewErrorMessage(fmt.Errorf("days must be from 1 through 365"))
					return
				}
			case "--callbacks":
				callbacks = strings.Split(args[i+1], ",")
			case "--listeners":
				listeners = strings.Split(args[i+1], ",")
			default:
				response.Message = message.NewErrorMessage(fmt.Errorf("unknown token option %s", args[i]))
				return
			}
		}
		created, err := rpc.CreateAutomationToken(args[2], strings.Split(args[3], ","), callbacks, listeners, time.Now().Add(time.Duration(days)*24*time.Hour))
		if err != nil {
			response.Message = message.NewErrorMessage(err)
			return
		}
		response.Secret = created.Secret
		response.Message = message.NewUserMessage(message.Success, fmt.Sprintf("Created token %s, expiring %s", created.Id, time.Unix(created.ExpiresUnix, 0).UTC().Format(time.RFC3339)))
	case "list":
		if len(args) != 2 {
			response.Message = message.NewUserMessage(message.Info, c.help.Usage())
			return
		}
		list, err := rpc.ListAutomationTokens()
		if err != nil {
			response.Message = message.NewErrorMessage(err)
			return
		}
		var rows []string
		for _, token := range list.Tokens {
			state := "active"
			if token.Revoked {
				state = "revoked"
			} else if time.Now().Unix() >= token.ExpiresUnix {
				state = "expired"
			}
			rows = append(rows, fmt.Sprintf("%s  %s  %s  %s  scopes=%s callbacks=%s listeners=%s", token.Id, token.Label, state, time.Unix(token.ExpiresUnix, 0).UTC().Format(time.RFC3339), strings.Join(token.Scopes, ","), strings.Join(token.CallbackIds, ","), strings.Join(token.ListenerIds, ",")))
		}
		if len(rows) == 0 {
			rows = append(rows, "No automation tokens")
		}
		response.Message = message.NewUserMessage(message.Plain, strings.Join(rows, "\n"))
	case "revoke":
		if len(args) != 3 {
			response.Message = message.NewUserMessage(message.Info, c.help.Usage())
			return
		}
		if err := rpc.RevokeAutomationToken(args[2]); err != nil {
			response.Message = message.NewErrorMessage(err)
			return
		}
		response.Message = message.NewUserMessage(message.Success, "Automation token revoked")
	default:
		response.Message = message.NewUserMessage(message.Info, c.help.Usage())
	}
	return
}

// Help returns the command's user-facing usage.
func (c *Command) Help(menu.Menu) help.Help { return c.help }

// Menu confines token management to the operator's main menu.
func (c *Command) Menu(m menu.Menu) bool { return m == menu.MAIN }

// OS marks token management as local CLI behavior.
func (c *Command) OS() os.OS { return os.LOCAL }

// String identifies the command in the repository.
func (c *Command) String() string { return "tokens" }
