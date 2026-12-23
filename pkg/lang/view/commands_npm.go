package view

import (
	"bytes"
	"encoding/json"
	"path"
)

// readNPMCommands reads the script names of a package.json. As npm does, a
// repeated key takes its last value.
func readNPMCommands(entry *CommandFile, src []byte) ([]Command, string) {
	src = bytes.TrimPrefix(src, []byte("\ufeff"))
	var manifest map[string]json.RawMessage
	if !json.Valid(src) || json.Unmarshal(src, &manifest) != nil {
		return nil, "invalid-json"
	}
	decoder := json.NewDecoder(bytes.NewReader(src))
	// members walks the object the decoder stands before.
	members := func(visit func(key string, line int) bool) bool {
		open, err := decoder.Token()
		if err != nil || open != json.Delim('{') {
			return false
		}
		for decoder.More() {
			key, err := decoder.Token()
			name, ok := key.(string)
			if err != nil || !ok || !visit(name, 1+bytes.Count(src[:decoder.InputOffset()], []byte("\n"))) {
				return false
			}
		}
		_, err = decoder.Token()
		return err == nil
	}
	var commands []Command
	var gaps []CommandGap
	skip := func() bool {
		var value json.RawMessage
		return decoder.Decode(&value) == nil
	}
	ok := members(func(key string, line int) bool {
		if key != "scripts" {
			return skip()
		}
		commands, gaps = nil, nil
		var scripts map[string]json.RawMessage
		if json.Unmarshal(manifest["scripts"], &scripts) != nil {
			gaps = []CommandGap{{File: entry.Path, Line: line, Reason: "scripts-not-object"}}
			return skip()
		}
		at := map[string]int{}
		return members(func(name string, line int) bool {
			var value any
			if decoder.Decode(&value) != nil {
				return false
			}
			if _, text := value.(string); !text {
				gaps = append(gaps, CommandGap{File: entry.Path, Line: line, Reason: "script-not-string"})
				return true
			}
			command := Command{Tool: ToolNPM, Name: name, Entry: entry.Path, File: entry.Path, Line: line, Dir: path.Dir(entry.Path), Callable: true}
			if i, seen := at[name]; seen {
				commands[i] = command
				return true
			}
			at[name] = len(commands)
			commands = append(commands, command)
			return true
		})
	})
	if !ok {
		return nil, "invalid-json"
	}
	entry.Gaps = append(entry.Gaps, gaps...)
	return commands, ""
}
