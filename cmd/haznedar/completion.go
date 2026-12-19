package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// builtins are the commands handled outside the API table (main.go and cli.go), with their help.
var builtins = map[string]string{
	"install":           "set Haznedar up as a service (again: upgrade it)",
	"serve":             "run the daemon",
	"info":              "what Haznedar knows about this system",
	"disks":             "disks and their health",
	"pools":             "pools and their state",
	"pool-create":       "create a pool",
	"pool-remove":       "remove a pool from Haznedar (--destroy erases it)",
	"shares":            "shares",
	"share-save":        "create or change a share",
	"share-delete":      "delete a share",
	"snapshots":         "a share's snapshots and schedule",
	"snapshot-take":     "take a snapshot",
	"snapshot-delete":   "delete a snapshot",
	"snapshot-restore":  "files back as in the snapshot",
	"snapshot-schedule": "set a share's snapshot schedule",
	"alerts":            "check now and list open problems",
	"alerts-test":       "send a test message",
	"monitor":           "open problems, history and settings",
	"notify-set":        "e-mail and webhook settings",
	"maintenance-set":   "SMART test and scrub schedule",
	"metrics":           "the Prometheus metrics",
	"scrub":             "check every block of a pool now",
	"users":             "users and groups",
	"user-create":       "create a share user",
	"user-delete":       "delete a user",
	"jobs":              "recent jobs",
	"ledger":            "every change Haznedar made to this system",
	"uninstall":         "undo every change Haznedar made",
	"webdav":            "run the WebDAV server",
	"completion":        "print a shell completion script (bash, zsh, fish)",
	"version":           "the version",
	"help":              "the commands",
}

// flags of the commands that take some.
var cmdFlags = map[string][]string{
	"pool-remove":  {"--destroy"},
	"share-delete": {"--delete-data"},
	"uninstall":    {"--yes"},
	"completion":   {"bash", "zsh", "fish"},
}

// commandHelp is every command with its one-line help, sorted.
func commandHelp() [][2]string {
	all := map[string]string{}
	for n, h := range builtins {
		all[n] = h
	}
	for n, c := range apiCmds {
		all[n] = c.Help
	}
	out := make([][2]string, 0, len(all))
	for n, h := range all {
		out = append(out, [2]string{n, h})
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

func completion(w io.Writer, shell string) error {
	cmds := commandHelp()
	names := make([]string, len(cmds))
	for i, c := range cmds {
		names[i] = c[0]
	}
	flagCases := func(format string) string {
		var b strings.Builder
		keys := make([]string, 0, len(cmdFlags))
		for k := range cmdFlags {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, format, k, strings.Join(cmdFlags[k], " "))
		}
		return b.String()
	}
	switch shell {
	case "bash":
		fmt.Fprintf(w, `# bash completion for haznedar: haznedar completion bash > /etc/bash_completion.d/haznedar
_haznedar() {
	local cur=${COMP_WORDS[COMP_CWORD]} words=
	if [ "$COMP_CWORD" -eq 1 ]; then
		words="%s"
	else
		case ${COMP_WORDS[1]} in
%s		esac
	fi
	mapfile -t COMPREPLY < <(compgen -W "$words" -- "$cur")
}
complete -F _haznedar haznedar
`, strings.Join(names, " "), flagCases("\t\t%s) words=\"%s\" ;;\n"))
	case "zsh":
		var b strings.Builder
		for _, c := range cmds {
			fmt.Fprintf(&b, "\t\t%q\n", c[0]+":"+strings.ReplaceAll(c[1], ":", `\:`))
		}
		fmt.Fprintf(w, `#compdef haznedar
# zsh completion for haznedar: haznedar completion zsh > "${fpath[1]}/_haznedar"
_haznedar() {
	local -a cmds
	cmds=(
%s	)
	if (( CURRENT == 2 )); then
		_describe 'command' cmds
		return
	fi
	case $words[2] in
%s	esac
}
_haznedar "$@"
`, b.String(), flagCases("\t%s) compadd -- %s ;;\n"))
	case "fish":
		fmt.Fprintln(w, "# fish completion for haznedar: haznedar completion fish > ~/.config/fish/completions/haznedar.fish")
		fmt.Fprintln(w, "complete -c haznedar -f")
		for _, c := range cmds {
			fmt.Fprintf(w, "complete -c haznedar -n __fish_use_subcommand -a %s -d %s\n", c[0], fishQuote(c[1]))
		}
		keys := make([]string, 0, len(cmdFlags))
		for k := range cmdFlags {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(w, "complete -c haznedar -n '__fish_seen_subcommand_from %s' -a %s\n", k, fishQuote(strings.Join(cmdFlags[k], " ")))
		}
	default:
		return fmt.Errorf("usage: haznedar completion bash|zsh|fish")
	}
	return nil
}

func fishQuote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}
