// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package spec

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/distribution/reference"
	dockertypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/microstacks/shell/engine"
	stackruntime "github.com/microstacks/shell/runtime"
	"github.com/microstacks/stack/block"
	"github.com/urfave/cli"
)

const GithubLabel = "com.microstacks.github"

func Flags() []cli.Flag {
	return []cli.Flag{
		cli.StringSliceFlag{
			Name:  "env, e",
			Usage: "Environment variables `KEY=VAL`",
		},
		cli.StringSliceFlag{
			Name:  "label, l",
			Usage: "Block label `KEY=VALUE`",
		},
		cli.StringSliceFlag{
			Name:  "endpoint, ep",
			Usage: "Published endpoint `PORT/PROTOCOL`",
		},
		cli.StringSliceFlag{
			Name:  "mask",
			Usage: "Mask image endpoint `PORT/PROTOCOL` from parent exports",
		},
		cli.StringSliceFlag{
			Name:  "require",
			Usage: "Require dependency endpoint `HOST:PORT` before starting the task",
		},
		cli.StringSliceFlag{
			Name:  "volume, v",
			Usage: "Volume mount `SOURCE:TARGET`",
		},
		cli.StringSliceFlag{
			Name:  "command, cmd",
			Usage: "Command to execute",
		},
		cli.StringSliceFlag{
			Name:  "arguments, args",
			Usage: "Command argument",
		},
		cli.BoolFlag{
			Name:  "healthcheck",
			Usage: "Enable image healthcheck",
		},
		cli.BoolFlag{
			Name:  "no-restart",
			Usage: "Do not restart the task after the container exits",
		},
	}
}

func Image(ref string) block.Image {
	named, err := reference.ParseNormalizedNamed(ref)
	if err != nil {
		tokens := strings.Split(ref, ":")
		image := block.Image{Name: tokens[0], Version: "latest"}
		if len(tokens) > 1 {
			image.Version = tokens[1]
		}
		return image
	}
	named = reference.TagNameOnly(named)

	version := "latest"
	if tagged, ok := named.(reference.NamedTagged); ok {
		version = tagged.Tag()
	}
	return block.Image{Name: reference.FamiliarName(named), Version: version}
}

func Decode(context *cli.Context, metadata dockertypes.ImageInspect) ([]block.Template, error) {
	return DecodeWithTrailing(context, metadata, nil)
}

func DecodeWithTrailing(context *cli.Context, metadata dockertypes.ImageInspect, trailing []string) ([]block.Template, error) {
	var templates []block.Template
	var mounts []block.Volume

	templates = append(templates, Extract(metadata)...)

	for _, env := range context.StringSlice("env") {
		key, value, _ := strings.Cut(env, "=")
		templates = append(templates, block.Env{Key: key, Value: value})
	}

	for _, label := range context.StringSlice("label") {
		key, value, _ := strings.Cut(label, "=")
		templates = append(templates, block.ContainerLabel{Key: key, Value: value})
	}

	for _, entry := range context.StringSlice("volume") {
		volume, err := Volume(entry)
		if err != nil {
			return nil, err
		}
		mounts = append(mounts, volume)
		templates = append(templates, volume)
	}

	execute, err := CommandTemplates(context, trailing)
	if err != nil {
		return nil, err
	}
	templates = append(templates, execute...)

	masked, err := Endpoints(context.StringSlice("mask"))
	if err != nil {
		return nil, err
	}
	for _, endpoint := range masked {
		templates = append(templates, Mask{Endpoint: endpoint})
	}

	for _, endpoint := range context.StringSlice("endpoint") {
		parsed, err := Endpoint(endpoint)
		if err != nil {
			return nil, err
		}
		templates = append(templates, parsed)
	}

	if !context.Bool("healthcheck") {
		templates = append(templates, block.Health{Disabled: true})
	}
	if context.Bool("no-restart") {
		templates = append(templates, block.Label{Key: block.RESTART, Value: block.RESTART_NONE})
	}

	for _, volume := range Override(volumes(metadata), mounts) {
		templates = append([]block.Template{volume}, templates...)
	}

	return templates, nil
}

func CommandTemplates(context *cli.Context, trailing []string) ([]block.Template, error) {
	command := context.StringSlice("command")
	arguments := context.StringSlice("arguments")
	if len(trailing) > 0 {
		if !hasCommandSeparator(context) {
			return nil, fmt.Errorf("container command must follow --")
		}
		if len(command) > 0 || len(arguments) > 0 {
			return nil, fmt.Errorf("cannot use trailing command with --command or --arguments")
		}
		return []block.Template{
			block.Execute{Command: []string{trailing[0]}, Args: trailing[1:]},
		}, nil
	}

	var templates []block.Template
	if len(command) > 0 {
		templates = append(templates, block.Execute{Command: command})
	}

	if len(arguments) > 0 {
		templates = append(templates, block.Execute{Args: arguments})
	}

	return templates, nil
}

func hasCommandSeparator(context *cli.Context) bool {
	command := context.Command.Name
	if command == "" {
		return false
	}
	for index, arg := range os.Args {
		if arg != command {
			continue
		}
		for _, subarg := range os.Args[index+1:] {
			if subarg == "--" {
				return true
			}
		}
	}
	return false
}

func Endpoints(values []string) ([]block.Endpoint, error) {
	endpoints := make([]block.Endpoint, 0, len(values))
	for _, value := range values {
		endpoint, err := Endpoint(value)
		if err != nil {
			return nil, err
		}
		endpoints = append(endpoints, endpoint)
	}
	return endpoints, nil
}

func Endpoint(value string) (block.Endpoint, error) {
	var endpoint block.Endpoint
	fmt.Sscanf(value, "%d/%s", &endpoint.Port, &endpoint.Protocol)
	if endpoint.Port == 0 || strings.TrimSpace(endpoint.Protocol) == "" {
		return endpoint, fmt.Errorf("invalid endpoint %q: expected PORT/PROTOCOL", value)
	}
	return endpoint, nil
}

type Mask struct {
	Endpoint block.Endpoint
}

func (mask Mask) Apply(target block.Block) (block.Block, error) {
	return mask.Endpoint.Remove(nil)(target)
}

func Volume(notation string) (block.Volume, error) {
	pair := strings.SplitN(notation, ":", 2)
	if len(pair) != 2 {
		return block.Volume{
			Type:   block.Mount.Volume,
			Source: notation,
		}, nil
	}

	source := pair[0]
	target := pair[1]
	if strings.HasPrefix(source, ".") {
		absolute, err := filepath.Abs(source)
		if err != nil {
			return block.Volume{}, err
		}
		return block.Volume{
			Type:   block.Mount.Bind,
			Source: absolute,
			Target: target,
		}, nil
	}

	if filepath.IsAbs(source) {
		return block.Volume{
			Type:   block.Mount.Bind,
			Source: source,
			Target: target,
		}, nil
	}

	return block.Volume{
		Type:   block.Mount.Volume,
		Source: source,
		Target: target,
	}, nil
}

func Metadata(image block.Image, urls ...string) (dockertypes.ImageInspect, error) {
	reference := image.String()
	for _, url := range endpoints(urls...) {
		client, err := engine.Connect(url)
		if err != nil {
			continue
		}
		metadata, _, err := client.ImageInspectWithRaw(context.Background(), reference)
		_ = client.Close()
		if err == nil {
			return metadata, nil
		}
	}

	return remote(reference)
}

func endpoints(urls ...string) []string {
	seen := map[string]bool{}
	var values []string
	for _, url := range urls {
		url = strings.TrimSpace(url)
		if url != "" && !seen[url] {
			seen[url] = true
			values = append(values, url)
		}
	}
	if local := stackruntime.Local().URL(); local != "" && !seen[local] {
		values = append(values, local)
	}
	return values
}

func Override(volumes []block.Volume, mounts []block.Volume) []block.Volume {
	var filtered []block.Volume
	for _, volume := range volumes {
		replaced := false
		for _, mount := range mounts {
			if volume.Target != "" && volume.Target == mount.Target {
				replaced = true
				break
			}
		}
		if !replaced {
			filtered = append(filtered, volume)
		}
	}
	return filtered
}

func Extract(metadata dockertypes.ImageInspect) []block.Template {
	var templates []block.Template
	if metadata.Config == nil {
		return templates
	}

	templates = append(templates, block.Execute{
		Command: metadata.Config.Entrypoint,
		Args:    metadata.Config.Cmd,
	})

	for port := range metadata.Config.ExposedPorts {
		value := port.Int()
		if value < 0 || value > 65535 {
			continue
		}
		templates = append(templates, block.Endpoint{Port: uint16(value), Protocol: port.Proto()})
	}

	for _, env := range metadata.Config.Env {
		parsed, ok := block.Env{}.Parse(env)
		if !ok {
			continue
		}
		templates = append(templates, parsed)
	}

	for key, value := range metadata.Config.Labels {
		templates = append(templates, block.Label{Key: key, Value: value})
	}

	return templates
}

func volumes(metadata dockertypes.ImageInspect) []block.Volume {
	var volumes []block.Volume
	if metadata.Config == nil {
		return volumes
	}
	for target := range metadata.Config.Volumes {
		volumes = append(volumes, block.Volume{
			Type:   block.Mount.Volume,
			Source: "",
			Target: target,
		})
	}
	return volumes
}

func remote(image string) (dockertypes.ImageInspect, error) {
	target, err := locate(image)
	if err != nil {
		return dockertypes.ImageInspect{}, err
	}

	client := &http.Client{}
	token := ""
	body, err := request(client, target.manifest(target.ref), target.repository, accept, token)
	if challenge, ok := err.(challenge); ok {
		token, err = authenticate(client, challenge, target.repository)
		if err != nil {
			return dockertypes.ImageInspect{}, err
		}
		body, err = request(client, target.manifest(target.ref), target.repository, accept, token)
	}
	if err != nil {
		return dockertypes.ImageInspect{}, err
	}

	descriptor, err := configuration(client, target, body, token)
	if err != nil {
		return dockertypes.ImageInspect{}, err
	}

	body, err = request(client, target.blob(descriptor.Digest), target.repository, "", token)
	if err != nil {
		return dockertypes.ImageInspect{}, err
	}

	var payload config
	if err := json.Unmarshal(body, &payload); err != nil {
		return dockertypes.ImageInspect{}, err
	}
	if payload.Config == nil {
		payload.Config = &container.Config{}
	}

	return dockertypes.ImageInspect{
		ID:           descriptor.Digest,
		RepoTags:     []string{image},
		Config:       payload.Config,
		Architecture: payload.Architecture,
		Os:           payload.OS,
	}, nil
}

type registry struct {
	registry   string
	repository string
	ref        string
}

func locate(image string) (registry, error) {
	named, err := reference.ParseNormalizedNamed(image)
	if err != nil {
		return registry{}, err
	}
	named = reference.TagNameOnly(named)

	ref := "latest"
	if tagged, ok := named.(reference.NamedTagged); ok {
		ref = tagged.Tag()
	}
	if canonical, ok := named.(reference.Canonical); ok {
		ref = canonical.Digest().String()
	}

	host := reference.Domain(named)
	if host == "docker.io" || host == "index.docker.io" {
		host = "registry-1.docker.io"
	}

	return registry{
		registry:   host,
		repository: reference.Path(named),
		ref:        ref,
	}, nil
}

func (target registry) manifest(ref string) string {
	return fmt.Sprintf("https://%s/v2/%s/manifests/%s", target.registry, target.repository, url.PathEscape(ref))
}

func (target registry) blob(digest string) string {
	return fmt.Sprintf("https://%s/v2/%s/blobs/%s", target.registry, target.repository, url.PathEscape(digest))
}

type challenge map[string]string

type descriptor struct {
	MediaType string  `json:"mediaType"`
	Digest    string  `json:"digest"`
	Target    *target `json:"platform,omitempty"`
}

type target struct {
	Architecture string `json:"architecture"`
	OS           string `json:"os"`
	Variant      string `json:"variant,omitempty"`
}

type document struct {
	MediaType string       `json:"mediaType"`
	Manifests []descriptor `json:"manifests,omitempty"`
	Config    descriptor   `json:"config,omitempty"`
}

type config struct {
	Architecture string            `json:"architecture"`
	OS           string            `json:"os"`
	Config       *container.Config `json:"config"`
}

var accept = strings.Join([]string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.oci.image.manifest.v1+json",
	"application/vnd.docker.distribution.manifest.v2+json",
}, ", ")

func (challenge challenge) Error() string {
	return "registry authentication required"
}

func request(client *http.Client, address string, repository string, accept string, token string) ([]byte, error) {
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		request.Header.Set("Accept", accept)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusUnauthorized {
		challenge := parse(response.Header.Get("WWW-Authenticate"))
		if challenge["scope"] == "" {
			challenge["scope"] = "repository:" + repository + ":pull"
		}
		return nil, challenge
	}

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("registry request failed: %s", response.Status)
	}

	return io.ReadAll(response.Body)
}

func authenticate(client *http.Client, challenge challenge, repository string) (string, error) {
	realm := challenge["realm"]
	if realm == "" {
		return "", fmt.Errorf("registry authentication challenge missing realm")
	}

	values := url.Values{}
	if service := challenge["service"]; service != "" {
		values.Set("service", service)
	}
	scope := challenge["scope"]
	if scope == "" {
		scope = "repository:" + repository + ":pull"
	}
	values.Set("scope", scope)

	address := realm
	if strings.Contains(address, "?") {
		address += "&" + values.Encode()
	} else {
		address += "?" + values.Encode()
	}

	response, err := client.Get(address)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("registry authentication failed: %s", response.Status)
	}

	var payload struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return "", err
	}
	if payload.Token != "" {
		return payload.Token, nil
	}
	if payload.AccessToken != "" {
		return payload.AccessToken, nil
	}
	return "", fmt.Errorf("registry authentication returned no token")
}

func configuration(client *http.Client, target registry, body []byte, token string) (descriptor, error) {
	var document document
	if err := json.Unmarshal(body, &document); err != nil {
		return descriptor{}, err
	}

	if len(document.Manifests) > 0 {
		selected, err := choose(document.Manifests)
		if err != nil {
			return descriptor{}, err
		}
		body, err = request(client, target.manifest(selected.Digest), target.repository, accept, token)
		if err != nil {
			return descriptor{}, err
		}
		if err := json.Unmarshal(body, &document); err != nil {
			return descriptor{}, err
		}
	}

	if document.Config.Digest == "" {
		return descriptor{}, fmt.Errorf("registry manifest does not include an image config")
	}
	return document.Config, nil
}

func choose(manifests []descriptor) (descriptor, error) {
	system, architecture := prefer()
	for _, manifest := range manifests {
		if manifest.Target == nil {
			continue
		}
		if manifest.Target.OS == system && manifest.Target.Architecture == architecture {
			return manifest, nil
		}
	}
	for _, manifest := range manifests {
		if manifest.Target != nil && manifest.Target.OS == system {
			return manifest, nil
		}
	}
	if len(manifests) == 0 {
		return descriptor{}, fmt.Errorf("registry manifest list is empty")
	}
	return manifests[0], nil
}

func prefer() (string, string) {
	if platform := os.Getenv("DOCKER_DEFAULT_PLATFORM"); platform != "" {
		parts := strings.Split(platform, "/")
		if len(parts) >= 2 {
			return parts[0], parts[1]
		}
	}
	if runtime.GOOS == "linux" {
		return runtime.GOOS, runtime.GOARCH
	}
	return "linux", "amd64"
}

func parse(header string) challenge {
	result := challenge{}
	header = strings.TrimSpace(header)
	if !strings.HasPrefix(strings.ToLower(header), "bearer ") {
		return result
	}
	header = strings.TrimSpace(header[len("Bearer "):])

	for _, part := range split(header) {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		result[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"`)
	}
	return result
}

func split(header string) []string {
	var parts []string
	start := 0
	quoted := false
	for index, char := range header {
		switch char {
		case '"':
			quoted = !quoted
		case ',':
			if !quoted {
				parts = append(parts, strings.TrimSpace(header[start:index]))
				start = index + 1
			}
		}
	}
	parts = append(parts, strings.TrimSpace(header[start:]))
	return parts
}
