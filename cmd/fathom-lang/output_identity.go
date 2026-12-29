package main

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/lang/export"
)

// Use the same schema name as the command's public catalog. The tier
// belongs to the schema, independent of the binary or a symbol's evidence.
func identifyOutput(name string, raw []byte) ([]byte, error) {
	data, err := schemaFiles.ReadFile("schemas/" + name + ".schema.json")
	if err != nil {
		return nil, err
	}
	var contract struct {
		Tier string `json:"x-tier"`
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		return nil, err
	}
	b, err := export.IdentifyDocument(raw, name, contract.Tier)
	if err != nil {
		return nil, fmt.Errorf("identifying %s output: %w", name, err)
	}
	return b, nil
}

func writeDocument(out io.Writer, name string, value any) error {
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return writeIdentified(out, name, append(b, '\n'))
}

func writeCompactDocument(out io.Writer, name string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return writeIdentified(out, name, append(b, '\n'))
}

func writeIdentified(out io.Writer, name string, raw []byte) error {
	b, err := identifyOutput(name, raw)
	if err != nil {
		return err
	}
	_, err = out.Write(b)
	return err
}
