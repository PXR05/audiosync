package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"cymatic-sync/internal/config"
)

func (r *Runner) editSourceWizard(p *Prompter, store *config.Store, withIntro bool) error {
	if withIntro {
		p.Intro("Edit Music Source", "Update an existing music library source")
	}

	srcs := store.Sources()
	if len(srcs) == 0 {
		p.Warn("No music sources configured yet.")
		addNow, err := p.Confirm("Add a music source now?", true)
		if err != nil {
			return err
		}
		if !addNow {
			return ErrCancelled
		}
		_, err = r.addSourceAndReturn(p, store, false)
		if err != nil {
			return err
		}
		if withIntro {
			p.Outro("Setup complete.")
		}
		return nil
	}

	opts := make([]Option, len(srcs))
	for i, s := range srcs {
		state := "enabled"
		if !s.Enabled {
			state = "disabled"
		}
		opts[i] = Option{
			Value: s.ID,
			Label: s.Name,
			Hint:  fmt.Sprintf("%s · %s · %s", s.Type, describeSource(s), state),
		}
	}

	pickedOpt, err := p.Select("Select a music source to edit", opts, 0)
	if err != nil {
		return err
	}
	src, _ := store.GetSource(pickedOpt.Value)

	name, err := p.Text("Friendly name", src.Name, "", func(v string) error {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("source name is required")
		}
		return nil
	})
	if err != nil {
		return err
	}
	src.Name = strings.TrimSpace(name)

	enabled, err := p.Confirm("Source enabled?", src.Enabled)
	if err != nil {
		return err
	}
	src.Enabled = enabled

	switch src.Type {
	case config.SourceLocal:
		if err := r.editLocalSource(p, &src); err != nil {
			return err
		}
	case config.SourceAudioStream:
		if err := r.editAudioStreamSource(p, &src); err != nil {
			return err
		}
	case config.SourceSubsonic:
		if err := r.editSubsonicSource(p, &src); err != nil {
			return err
		}
	case config.SourceJellyfin:
		if err := r.editJellyfinSource(p, &src); err != nil {
			return err
		}
	case config.SourceSMB:
		if err := r.editSMBSource(p, &src); err != nil {
			return err
		}
	}

	if err := r.maybeTestAndUpdatePlaylist(p, store, &src); err != nil {
		return err
	}

	saved, err := store.SaveSource(src)
	if err != nil {
		return err
	}

	statusStr := "Enabled"
	if !saved.Enabled {
		statusStr = "Disabled"
	}
	p.Summary([][2]string{
		{"Name", saved.Name},
		{"Type", string(saved.Type)},
		{"Status", statusStr},
		{"Target", describeSource(saved)},
	})

	if withIntro {
		p.Outro("Updated music source \"" + saved.Name + "\".")
	} else {
		p.Success("Updated music source \"" + saved.Name + "\".")
	}
	return nil
}

func (r *Runner) editLocalSource(p *Prompter, src *config.Source) error {
	if src.Local == nil {
		src.Local = &config.LocalConfig{Recursive: true, AudioOnly: true}
	}
	for {
		val, err := p.Text("Directory path", src.Local.Path, "", func(v string) error {
			if strings.TrimSpace(v) == "" {
				return fmt.Errorf("directory path is required")
			}
			return nil
		})
		if err != nil {
			return err
		}
		expanded := expandHome(val)
		if info, statErr := os.Stat(expanded); statErr != nil || !info.IsDir() {
			p.Warn("Folder does not currently exist: " + expanded)
			reenter, cErr := p.Confirm("Re-enter a different path?", true)
			if cErr != nil {
				return cErr
			}
			if reenter {
				continue
			}
		}
		src.Local.Path = expanded
		break
	}

	var err error
	src.Local.Recursive, err = p.Confirm("Include subfolders?", src.Local.Recursive)
	if err != nil {
		return err
	}
	src.Local.AudioOnly, err = p.Confirm("Audio files only?", src.Local.AudioOnly)
	if err != nil {
		return err
	}
	src.Local.IncludeSidecars, err = p.Confirm("Include .lrc lyrics & cover art?", src.Local.IncludeSidecars)
	return err
}

func (r *Runner) editAudioStreamSource(p *Prompter, src *config.Source) error {
	if src.AudioStream == nil {
		src.AudioStream = &config.AudioStreamConfig{}
	}
	baseURL, err := p.Text("AudioStream server URL", src.AudioStream.BaseURL, "", validateHTTPURL)
	if err != nil {
		return err
	}
	user, err := p.Text("Username", src.AudioStream.Username, "", func(v string) error {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("username is required")
		}
		return nil
	})
	if err != nil {
		return err
	}
	src.AudioStream.BaseURL = strings.TrimSpace(baseURL)
	src.AudioStream.Username = strings.TrimSpace(user)

	changePass, err := p.Confirm("Change password?", false)
	if err != nil {
		return err
	}
	if changePass {
		pass, err := p.Password("New password", true)
		if err != nil {
			return err
		}
		src.AudioStream.Password = pass
	}
	return nil
}

func (r *Runner) editSubsonicSource(p *Prompter, src *config.Source) error {
	if src.Subsonic == nil {
		src.Subsonic = &config.SubsonicConfig{UseStreamFallback: true}
	}
	baseURL, err := p.Text("Subsonic / Navidrome URL", src.Subsonic.BaseURL, "", validateHTTPURL)
	if err != nil {
		return err
	}
	user, err := p.Text("Username", src.Subsonic.Username, "", func(v string) error {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("username is required")
		}
		return nil
	})
	if err != nil {
		return err
	}
	src.Subsonic.BaseURL = strings.TrimSpace(baseURL)
	src.Subsonic.Username = strings.TrimSpace(user)

	changePass, err := p.Confirm("Change password?", false)
	if err != nil {
		return err
	}
	if changePass {
		pass, err := p.Password("New password", true)
		if err != nil {
			return err
		}
		src.Subsonic.Password = pass
	}

	src.Subsonic.LegacyAuth, err = p.Confirm("Use legacy hex password auth?", src.Subsonic.LegacyAuth)
	if err != nil {
		return err
	}
	src.Subsonic.UseStreamFallback, err = p.Confirm("Fallback to stream.view if download fails?", src.Subsonic.UseStreamFallback)
	return err
}

func (r *Runner) editJellyfinSource(p *Prompter, src *config.Source) error {
	if src.Jellyfin == nil {
		src.Jellyfin = &config.JellyfinConfig{}
	}
	baseURL, err := p.Text("Jellyfin server URL", src.Jellyfin.BaseURL, "", validateHTTPURL)
	if err != nil {
		return err
	}
	src.Jellyfin.BaseURL = strings.TrimSpace(baseURL)

	updateAuth, err := p.Confirm("Update authentication credentials?", false)
	if err != nil {
		return err
	}
	if !updateAuth {
		return nil
	}

	defIdx := 0
	if src.Jellyfin.APIKey == "" && src.Jellyfin.Username != "" {
		defIdx = 1
	}
	authOpt, err := p.Select("Authentication method", []Option{
		{Value: "apikey", Label: "API key (recommended)", Hint: "Paste a Jellyfin API key"},
		{Value: "userpass", Label: "Username & password", Hint: "Sign in with a Jellyfin account"},
	}, defIdx)
	if err != nil {
		return err
	}

	if authOpt.Value == "apikey" {
		key, err := p.Password("API key", true)
		if err != nil {
			return err
		}
		src.Jellyfin.APIKey = strings.TrimSpace(key)
		src.Jellyfin.Username = ""
		src.Jellyfin.Password = ""
	} else {
		user, err := p.Text("Username", src.Jellyfin.Username, "", func(v string) error {
			if strings.TrimSpace(v) == "" {
				return fmt.Errorf("username is required")
			}
			return nil
		})
		if err != nil {
			return err
		}
		pass, err := p.Password("Password", true)
		if err != nil {
			return err
		}
		src.Jellyfin.APIKey = ""
		src.Jellyfin.Username = strings.TrimSpace(user)
		src.Jellyfin.Password = pass
	}
	return nil
}

func (r *Runner) editSMBSource(p *Prompter, src *config.Source) error {
	if src.SMB == nil {
		src.SMB = &config.SMBConfig{Port: 445, AudioOnly: true}
	}
	host, err := p.Text("Host / IP", src.SMB.Host, "", func(v string) error {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("host is required")
		}
		return nil
	})
	if err != nil {
		return err
	}
	defPort := src.SMB.Port
	if defPort <= 0 {
		defPort = 445
	}
	portStr, err := p.Text("Port", strconv.Itoa(defPort), "", func(v string) error {
		n, pErr := strconv.Atoi(strings.TrimSpace(v))
		if pErr != nil || n < 1 || n > 65535 {
			return fmt.Errorf("port must be between 1 and 65535")
		}
		return nil
	})
	if err != nil {
		return err
	}
	port, _ := strconv.Atoi(strings.TrimSpace(portStr))

	share, err := p.Text("Share name", src.SMB.Share, "", func(v string) error {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("share name is required")
		}
		return nil
	})
	if err != nil {
		return err
	}
	subPath, err := p.Text("Subfolder (optional)", src.SMB.SubPath, "enter '-' to clear", nil)
	if err != nil {
		return err
	}
	if strings.TrimSpace(subPath) == "-" {
		subPath = ""
	}
	user, err := p.Text("Username (optional)", src.SMB.Username, "enter '-' for guest", nil)
	if err != nil {
		return err
	}
	if strings.TrimSpace(user) == "-" {
		user = ""
	}

	src.SMB.Host = strings.TrimSpace(host)
	src.SMB.Port = port
	src.SMB.Share = strings.TrimSpace(share)
	src.SMB.SubPath = strings.TrimSpace(subPath)
	src.SMB.Username = strings.TrimSpace(user)

	if src.SMB.Username == "" {
		src.SMB.Password = ""
		src.SMB.Domain = ""
	} else {
		changePass, err := p.Confirm("Change password?", false)
		if err != nil {
			return err
		}
		if changePass {
			pass, err := p.Password("Password", false)
			if err != nil {
				return err
			}
			src.SMB.Password = pass
		}
		dom, err := p.Text("Domain (optional)", src.SMB.Domain, "enter '-' to clear", nil)
		if err != nil {
			return err
		}
		if strings.TrimSpace(dom) == "-" {
			dom = ""
		}
		src.SMB.Domain = strings.TrimSpace(dom)
	}

	src.SMB.AudioOnly, err = p.Confirm("Audio files only?", src.SMB.AudioOnly)
	if err != nil {
		return err
	}
	src.SMB.IncludeSidecars, err = p.Confirm("Include .lrc lyrics & cover art?", src.SMB.IncludeSidecars)
	return err
}

func (r *Runner) maybeTestAndUpdatePlaylist(p *Prompter, store *config.Store, src *config.Source) error {
	doTest, err := p.Confirm("Test connection now?", true)
	if err != nil {
		return err
	}
	if !doTest || r.TestSource == nil {
		return nil
	}

	p.StepInfo("Testing connection...")
	ctx, cancel := r.newTimeoutCtx(20 * time.Second)
	info, testErr := r.TestSource(ctx, *src, store.Settings().AudioExtensions)
	cancel()

	if testErr != nil || !info.OK {
		msg := "Connection failed"
		if testErr != nil {
			msg = testErr.Error()
		} else if info.Message != "" {
			msg = info.Message
		}
		p.Warn(msg)
		saveAnyway, cErr := p.Confirm("Save changes anyway?", false)
		if cErr != nil {
			return cErr
		}
		if !saveAnyway {
			return ErrCancelled
		}
		return nil
	}

	p.Success(info.Message)

	if r.ListPlaylists != nil && (src.Type == config.SourceAudioStream || src.Type == config.SourceSubsonic || src.Type == config.SourceJellyfin) {
		pCtx, pCancel := r.newTimeoutCtx(20 * time.Second)
		playlists, pErr := r.ListPlaylists(pCtx, *src, store.Settings().AudioExtensions)
		pCancel()
		if pErr == nil && len(playlists) > 0 {
			curID := currentSourcePlaylistID(*src)
			opts := make([]Option, 0, len(playlists)+1)
			opts = append(opts, Option{Value: "", Label: "All library tracks", Hint: "Sync entire library"})
			defIdx := 0
			for i, pl := range playlists {
				if pl.ID == curID {
					defIdx = i + 1
				}
				opts = append(opts, Option{
					Value: pl.ID,
					Label: pl.Name,
					Hint:  fmt.Sprintf("%d tracks", pl.Count),
				})
			}
			picked, selErr := p.Select("Playlist filter (optional)", opts, defIdx)
			if selErr != nil {
				return selErr
			}
			setSourcePlaylist(src, picked.Value, picked.Label)
		}
	}
	return nil
}

func currentSourcePlaylistID(src config.Source) string {
	switch src.Type {
	case config.SourceAudioStream:
		if src.AudioStream != nil {
			return src.AudioStream.PlaylistID
		}
	case config.SourceSubsonic:
		if src.Subsonic != nil {
			return src.Subsonic.PlaylistID
		}
	case config.SourceJellyfin:
		if src.Jellyfin != nil {
			return src.Jellyfin.PlaylistID
		}
	}
	return ""
}

func setSourcePlaylist(src *config.Source, id, name string) {
	if id == "" {
		name = ""
	}
	switch src.Type {
	case config.SourceAudioStream:
		if src.AudioStream != nil {
			src.AudioStream.PlaylistID = id
			src.AudioStream.PlaylistName = name
		}
	case config.SourceSubsonic:
		if src.Subsonic != nil {
			src.Subsonic.PlaylistID = id
			src.Subsonic.PlaylistName = name
		}
	case config.SourceJellyfin:
		if src.Jellyfin != nil {
			src.Jellyfin.PlaylistID = id
			src.Jellyfin.PlaylistName = name
		}
	}
}
