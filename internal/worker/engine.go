package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
)

type engineClient struct{ transport http.RoundTripper }

// A single local socket, no proxy, Docker CLI config, registry or redirect.
func dockerEngine(socket string) engineClient {
	return engineClient{&http.Transport{
		DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 16 << 10,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
}

var (
	errMissingImage = errors.New("restricted verification needs the pinned Go image in the local Docker cache")
	errConflict     = errors.New("Docker container name already in use")
)

func (engine engineClient) request(ctx context.Context, method, path string, body any, status int, out any) error {
	var input bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&input).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://localhost/v1.45"+path, &input)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := engine.transport.RoundTrip(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("restricted verification could not reach the local Docker engine")
	}
	defer resp.Body.Close()
	if resp.StatusCode != status {
		if strings.HasPrefix(path, "/containers/create?") {
			switch resp.StatusCode {
			case 404:
				return errMissingImage
			case 409:
				return errConflict
			}
		}
		if method == "DELETE" && resp.StatusCode == 404 {
			return nil
		}
		return fmt.Errorf("Docker %s %s returned HTTP %d", method, path, resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	const maxResponse = 128 << 10
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || len(data) > maxResponse || json.Unmarshal(data, out) != nil {
		return errors.New("Docker returned an invalid or oversized response")
	}
	return nil
}

// Check the recorded configuration before starting the job. Actual enforcement
// still depends on the trusted daemon, its Linux kernel and the pinned image.
func (engine engineClient) check(ctx context.Context, path, dir string) error {
	var job struct {
		Config struct {
			Image, User, WorkingDir string
			Entrypoint, Cmd         []string
		}
		HostConfig struct {
			Privileged, ReadonlyRootfs              bool
			NetworkMode, IpcMode                    string
			SecurityOpt, CapDrop, CapAdd            []string
			Memory, MemorySwap, NanoCpus, PidsLimit int64
			LogConfig                               struct{ Type string }
			Tmpfs                                   map[string]string
		}
		Mounts []struct {
			Type, Source, Destination string
			RW                        *bool
		}
	}
	if err := engine.request(ctx, "GET", path+"/json", nil, 200, &job); err != nil {
		return err
	}
	c, h := job.Config, job.HostConfig
	if c.Image != fixtureImage || c.User != fixtureUser || c.WorkingDir != "/fixture" ||
		!slices.Equal(c.Entrypoint, []string{"/usr/local/go/bin/go"}) ||
		!slices.Equal(c.Cmd, goTestArgs) {
		return errors.New("Docker did not confirm the pinned fixture command and user")
	}
	if h.Privileged || !h.ReadonlyRootfs || h.NetworkMode != "none" || h.IpcMode != "none" ||
		!slices.Equal(h.SecurityOpt, []string{"no-new-privileges"}) || len(h.CapAdd) != 0 || !slices.Equal(h.CapDrop, []string{"ALL"}) {
		return errors.New("Docker did not confirm the isolation settings")
	}
	if h.Memory != memoryBytes || h.MemorySwap != memoryBytes || h.NanoCpus != 1_000_000_000 || h.PidsLimit != 96 ||
		h.LogConfig.Type != "none" || len(h.Tmpfs) != 1 || h.Tmpfs["/tmp"] != scratch {
		return errors.New("Docker did not confirm resource limits")
	}
	if len(job.Mounts) != 1 || job.Mounts[0].Type != "bind" || job.Mounts[0].Source != dir ||
		job.Mounts[0].Destination != "/fixture" || job.Mounts[0].RW == nil || *job.Mounts[0].RW {
		return errors.New("Docker did not confirm the single read-only fixture mount")
	}
	return nil
}
