package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"time"
)

// Private, authenticated loopback controller exists only in runtime config.
// It is never put in persistent settings or returned to browsers.
type groupController struct{ addr, secret string }

func prepareGroupController(settings Settings, profiles []Profile, path, dir string) (string, string, groupController, error) {
	var result groupController
	if settings.ClashAPIListen != "" {
		return path, dir, result, nil
	} // Never replace a user controller.
	used := false
	for _, in := range effectiveInbounds(settings) {
		if in.Enabled {
			used = true
			break
		}
	}
	if !used {
		return path, dir, result, nil
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return path, dir, result, err
	}
	addr := listener.Addr().String()
	listener.Close()
	var key [32]byte
	if _, err = rand.Read(key[:]); err != nil {
		return path, dir, result, err
	}
	if dir == "" {
		dir, err = os.MkdirTemp("", "octag-")
		if err != nil {
			return path, dir, result, err
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return path, dir, result, err
	}
	var config map[string]interface{}
	if err = json.Unmarshal(data, &config); err != nil {
		return path, dir, result, err
	}
	exp, ok := config["experimental"].(map[string]interface{})
	if !ok {
		exp = map[string]interface{}{}
		config["experimental"] = exp
	}
	secret := hex.EncodeToString(key[:])
	exp["clash_api"] = map[string]interface{}{"external_controller": addr, "secret": secret}
	data, err = json.Marshal(config)
	if err != nil {
		return path, dir, result, err
	}
	path = filepath.Join(dir, "group-config.json")
	if err = os.WriteFile(path, data, 0600); err != nil {
		return path, dir, result, err
	}
	return path, dir, groupController{addr, secret}, nil
}

type groupRuntimeStatus struct {
	ProfileID string `json:"profileId,omitempty"`
	State     string `json:"state"`
}

func (a *App) groupStatus(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	saved := a.store.settingsSnapshot()
	result := map[string]groupRuntimeStatus{}
	for _, g := range saved.Groups {
		result[g.ID] = groupRuntimeStatus{State: "unavailable"}
	}
	coreRunner.mu.Lock()
	cmd := coreRunner.cmd
	started := coreRunner.startedAt
	ctl := coreRunner.groupController
	active := cloneJSON(coreRunner.activeSettings)
	coreRunner.mu.Unlock()
	if cmd == nil || ctl.addr == "" {
		writeJSON(w, 200, result)
		return
	}
	client := http.Client{Timeout: 1200 * time.Millisecond, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(req.Context(), "GET", "http://"+ctl.addr+"/proxies", nil)
	if err != nil {
		writeJSON(w, 200, result)
		return
	}
	request.Header.Set("Authorization", "Bearer "+ctl.secret)
	response, err := client.Do(request)
	if err != nil {
		writeJSON(w, 200, result)
		return
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		writeJSON(w, 200, result)
		return
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 2<<20+1))
	if err != nil || len(data) > 2<<20 {
		writeJSON(w, 200, result)
		return
	}
	var payload struct {
		Proxies map[string]struct {
			Now string   `json:"now"`
			All []string `json:"all"`
		} `json:"proxies"`
	}
	if json.Unmarshal(data, &payload) != nil {
		writeJSON(w, 200, result)
		return
	}
	coreRunner.mu.Lock()
	same := coreRunner.cmd == cmd && coreRunner.startedAt.Equal(started) && coreRunner.groupController == ctl
	coreRunner.mu.Unlock()
	if !same {
		writeJSON(w, 200, result)
		return
	}
	for _, g := range saved.Groups {
		var ag *FallbackGroup
		for i := range active.Groups {
			if active.Groups[i].ID == g.ID {
				ag = &active.Groups[i]
				break
			}
		}
		if ag == nil || !reflect.DeepEqual(ag.Profiles, g.Profiles) || (ag.Type == "urltest") != (g.Type == "urltest") {
			continue
		}
		x, ok := payload.Proxies["fallback-"+g.ID]
		if !ok {
			result[g.ID] = groupRuntimeStatus{State: "inactive"}
			continue
		}
		if x.Now == "" {
			result[g.ID] = groupRuntimeStatus{State: "waiting"}
			continue
		}
		for _, id := range g.Profiles {
			if x.Now == "profile-"+id {
				result[g.ID] = groupRuntimeStatus{State: "selected", ProfileID: id}
				break
			}
		}
	}
	writeJSON(w, 200, result)
}
