// Local Hello demonstrates the lifetime and configuration of a local application.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

type values struct {
	Message string `json:"message"`
}

type status struct {
	Connected bool   `json:"connected"`
	Values    values `json:"values"`
}

func load(file string) (values, error) {
	var settings values
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return values{Message: "Hello from BliKVM"}, nil
	}
	if err != nil {
		return settings, err
	}
	return settings, json.Unmarshal(data, &settings)
}

func save(file string, settings values) error {
	output, err := os.CreateTemp(filepath.Dir(file), ".hello-settings-")
	if err != nil {
		return err
	}
	defer os.Remove(output.Name())
	if err := errors.Join(json.NewEncoder(output).Encode(settings), output.Close()); err != nil {
		return err
	}
	return os.Rename(output.Name(), file)
}

func serve(socket, config string) error {
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer listener.Close()
	for {
		client, err := listener.Accept()
		if err != nil {
			return err
		}
		_ = client.SetWriteDeadline(time.Now().Add(time.Second))
		settings, err := load(config)
		if err == nil {
			_ = json.NewEncoder(client).Encode(status{Connected: true, Values: settings})
		}
		_ = client.Close()
	}
}

func run() error {
	state, runtime := os.Getenv("BLIKVM_EXTENSION_STATE"), os.Getenv("BLIKVM_EXTENSION_RUN")
	if len(os.Args) != 2 || state == "" || runtime == "" {
		return errors.New("expected an App Center action and runtime directories")
	}
	config := filepath.Join(state, "hello-settings.json")
	socket := filepath.Join(runtime, "hello.sock")
	switch os.Args[1] {
	case "serve":
		return serve(socket, config)
	case "config":
		settings, err := load(config)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(status{Values: settings})
	case "status":
		client, err := net.DialTimeout("unix", socket, time.Second)
		if err != nil {
			return err
		}
		defer client.Close()
		_ = client.SetReadDeadline(time.Now().Add(time.Second))
		var current status
		if err := json.NewDecoder(client).Decode(&current); err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(current)
	case "connect":
		var settings values
		if err := json.NewDecoder(os.Stdin).Decode(&settings); err != nil {
			return err
		}
		if settings.Message == "" {
			settings.Message = "Hello from BliKVM"
		}
		return save(config, settings)
	case "disconnect":
		// App Center stops the service after this action completes.
		return nil
	default:
		return errors.New("unknown App Center action")
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
