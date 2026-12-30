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

package transfers

import (
	"fmt"
	"github.com/Ne0nd0g/merlin-cli/commands"
	"github.com/Ne0nd0g/merlin-cli/entity/help"
	"github.com/Ne0nd0g/merlin-cli/entity/menu"
	"github.com/Ne0nd0g/merlin-cli/entity/os"
	"github.com/Ne0nd0g/merlin-cli/message"
	"github.com/Ne0nd0g/merlin-cli/services/rpc"
	"github.com/chzyer/readline"
	"github.com/google/uuid"
	"github.com/mattn/go-shellwords"
)

// Command exposes on-demand transfer progress and cancellation in both menus.
type Command struct{ name string }

// NewCommand registers either transfers (list) or transfer (detail/cancel).
func NewCommand(name string) *Command { return &Command{name: name} }

// String returns the command name.
func (c *Command) String() string { return c.name }

// OS marks this command as local CLI behavior.
func (c *Command) OS() os.OS { return os.LOCAL }

// Menu limits transfer commands to the Agent and main menus.
func (c *Command) Menu(m menu.Menu) bool {
	return m == menu.MAIN || m == menu.AGENT || m == menu.ALLMENUS
}

// Help describes progress and cancellation timing.
func (c *Command) Help(menu.Menu) help.Help {
	return help.NewHelp("Show or cancel bounded file transfers", "transfer <job-id>", "Queries do not trigger check-ins. Remote cleanup follows normal Agent timing.", "transfers | transfer <job-id> | transfer cancel <job-id>")
}

// Completer provides the cancellation subcommand.
func (c *Command) Completer(menu.Menu, uuid.UUID) readline.PrefixCompleterInterface {
	return readline.PcItem(c.name, readline.PcItem("cancel"))
}

// Do parses the operator command and calls the typed transfer service.
func (c *Command) Do(m menu.Menu, id uuid.UUID, text string) (response commands.Response) {
	args, err := shellwords.Parse(text)
	if err != nil {
		response.Message = message.NewErrorMessage(err)
		return
	}
	if c.name == "transfers" && len(args) == 1 {
		if m == menu.MAIN {
			id = uuid.Nil
		}
		response.Message = rpc.Transfers(id)
		return
	}
	if c.name == "transfer" && len(args) == 2 {
		response.Message = rpc.TransferDetail(args[1], false)
		return
	}
	if c.name == "transfer" && len(args) == 3 && args[1] == "cancel" {
		response.Message = rpc.TransferDetail(args[2], true)
		return
	}
	response.Message = message.NewUserMessage(message.Info, fmt.Sprintf("Usage: %s", "transfers | transfer <job-id> | transfer cancel <job-id>"))
	return
}
