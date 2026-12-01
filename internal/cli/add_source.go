package cli

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"cymatic-sync/internal/config"
)

func (r *Runner) addSourceWizard(p *Prompter, store *config.Store, withIntro bool) error {
	_, err := r.addSourceAndReturn(p, store, withIntro)
	return err
}

func (r *Runner) addSourceAndReturn(p *Prompter, store *config.Store, withIntro bool) (config.Source, error) {
	if withIntro {
		p.Intro("Add Music Source", "Step-by-step library setup")
	}

	typeOpt, err := p.Select("Choose source type", []Option{
		{Value: string(config.SourceAudioStream), Label: "AudioStream", Hint: "Your AudioStream server"},
		{Value: string(config.SourceSubsonic), Label: "Subsonic", Hint: "Navidrome / OpenSubsonic"},
		{Value: string(config.SourceJellyfin), Label: "Jellyfin", Hint: "Jellyfin audio library"},
		{Value: string(config.SourceLocal), Label: "Local folder", Hint: "Music folder on this PC"},
		{Value: string(config.SourceSMB), Label: "SMB share", Hint: "NAS or network folder"},
	}, 0)
	if err != nil {
		return config.Source{}, err
	}

	srcType := config.SourceType(typeOpt.Value)
	name, err := p.Text("Friendly name", typeOpt.Label, "", func(v string) error {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("source name is required")
		}
		return nil
	})
	if err != nil {
		return config.Source{}, err
	}

	src := config.Source{
		Name:    strings.TrimSpace(name),
		Type:    srcType,
		Enabled: true,
	}

	switch srcType {
	case config.SourceLocal:
		if err := r.promptLocalSource(p, &src); err != nil {
			return config.Source{}, err
		}
	case config.SourceAudioStream:
		if err := r.promptAudioStreamSource(p, &src); err != nil {
			return config.Source{}, err
		}
	case config.SourceSubsonic:
		if err := r.promptSubsonicSource(p, &src); err != nil {
			return config.Source{}, err
		}
	case config.SourceJellyfin:
		if err := r.promptJellyfinSource(p, &src); err != nil {
			return config.Source{}, err
		}
	case config.SourceSMB:
		if err := r.promptSMBSource(p, &src); err != nil {
			return config.Source{}, err
		}
	}

	if err := r.maybeTestAndPickPlaylist(p, store, &src); err != nil {
		return config.Source{}, err
	}

	saved, err := store.SaveSource(src)
	if err != nil {
		return config.Source{}, err
	}

	p.Summary([][2]string{
		{"Name", saved.Name},
		{"Type", string(saved.Type)},
		{"Target", describeSource(saved)},
	})

	if withIntro {
		if len(store.Devices()) == 0 {
			p.StepInfo("Next: run 'audiosync add device' to add a target player or folder.")
		} else {
			p.StepInfo("Next: run 'audiosync add rule' to link this source to a device.")
		}
		p.Outro("Saved music source \"" + saved.Name + "\".")
	} else {
		p.Success("Saved music source \"" + saved.Name + "\".")
	}
	return saved, nil
}

func validateHTTPURL(v string) error {
	u, err := url.Parse(strings.TrimSpace(v))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("enter a valid http:// or https:// URL")
	}
	return nil
}

func (r *Runner) promptLocalSource(p *Prompter, src *config.Source) error {
	var dirPath string
	for {
		val, err := p.Text("Directory path", "", "e.g. ~/Music or C:\\Music\\FLAC", func(v string) error {
			if strings.TrimSpace(v) == "" {
				return fmt.Errorf("directory path is required")
			}
			return nil
		})
		if err != nil {
			return err
		}
		expanded := expandHome(val)
		info, statErr := os.Stat(expanded)
		if statErr != nil || !info.IsDir() {
			p.Warn("Folder does not currently exist: " + expanded)
			reenter, cErr := p.Confirm("Re-enter a different path?", true)
			if cErr != nil {
				return cErr
			}
			if reenter {
				continue
			}
		}
		dirPath = expanded
		break
	}

	recursive, err := p.Confirm("Include subfolders?", true)
	if err != nil {
		return err
	}
	audioOnly, err := p.Confirm("Audio files only?", true)
	if err != nil {
		return err
	}
	includeSidecars, err := p.Confirm("Include .lrc lyrics & cover art?", false)
	if err != nil {
		return err
	}

	src.Local = &config.LocalConfig{
		Path:            dirPath,
		Recursive:       recursive,
		AudioOnly:       audioOnly,
		IncludeSidecars: includeSidecars,
	}
	return nil
}

func (r *Runner) promptAudioStreamSource(p *Prompter, src *config.Source) error {
	baseURL, err := p.Text("AudioStream server URL", "http://localhost:3000", "", validateHTTPURL)
	if err != nil {
		return err
	}
	user, err := p.Text("Username", "", "", func(v string) error {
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
	src.AudioStream = &config.AudioStreamConfig{
		BaseURL:  strings.TrimSpace(baseURL),
		Username: strings.TrimSpace(user),
		Password: pass,
	}
	return nil
}

func (r *Runner) promptSubsonicSource(p *Prompter, src *config.Source) error {
	baseURL, err := p.Text("Subsonic / Navidrome URL", "", "https://music.example.com", validateHTTPURL)
	if err != nil {
		return err
	}
	user, err := p.Text("Username", "", "", func(v string) error {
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

	legacyAuth := false
	useFallback := true
	adv, err := p.Confirm("Configure advanced Subsonic auth options?", false)
	if err != nil {
		return err
	}
	if adv {
		legacyAuth, err = p.Confirm("Use legacy hex password auth?", false)
		if err != nil {
			return err
		}
		useFallback, err = p.Confirm("Fallback to stream.view if download fails?", true)
		if err != nil {
			return err
		}
	}

	src.Subsonic = &config.SubsonicConfig{
		BaseURL:           strings.TrimSpace(baseURL),
		Username:          strings.TrimSpace(user),
		Password:          pass,
		LegacyAuth:        legacyAuth,
		UseStreamFallback: useFallback,
	}
	return nil
}

func (r *Runner) promptJellyfinSource(p *Prompter, src *config.Source) error {
	baseURL, err := p.Text("Jellyfin server URL", "http://localhost:8096", "", validateHTTPURL)
	if err != nil {
		return err
	}
	authOpt, err := p.Select("Authentication method", []Option{
		{Value: "apikey", Label: "API key (recommended)", Hint: "Paste a Jellyfin API key"},
		{Value: "userpass", Label: "Username & password", Hint: "Sign in with a Jellyfin account"},
	}, 0)
	if err != nil {
		return err
	}

	jf := &config.JellyfinConfig{
		BaseURL: strings.TrimSpace(baseURL),
	}
	if authOpt.Value == "apikey" {
		key, err := p.Password("API key", true)
		if err != nil {
			return err
		}
		jf.APIKey = strings.TrimSpace(key)
	} else {
		user, err := p.Text("Username", "", "", func(v string) error {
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
		jf.Username = strings.TrimSpace(user)
		jf.Password = pass
	}
	src.Jellyfin = jf
	return nil
}

func (r *Runner) promptSMBSource(p *Prompter, src *config.Source) error {
	host, err := p.Text("Host / IP", "", "e.g. 192.168.1.50 or nas.local", func(v string) error {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("host is required")
		}
		return nil
	})
	if err != nil {
		return err
	}
	portStr, err := p.Text("Port", "445", "", func(v string) error {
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

	share, err := p.Text("Share name", "", "e.g. music", func(v string) error {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("share name is required")
		}
		return nil
	})
	if err != nil {
		return err
	}
	subPath, err := p.Text("Subfolder (optional)", "", "leave blank for share root", nil)
	if err != nil {
		return err
	}
	user, err := p.Text("Username (optional)", "", "leave blank for guest", nil)
	if err != nil {
		return err
	}
	var pass, domain string
	if strings.TrimSpace(user) != "" {
		pass, err = p.Password("Password", false)
		if err != nil {
			return err
		}
		domain, err = p.Text("Domain (optional)", "", "", nil)
		if err != nil {
			return err
		}
	}
	audioOnly, err := p.Confirm("Audio files only?", true)
	if err != nil {
		return err
	}
	includeSidecars, err := p.Confirm("Include .lrc lyrics & cover art?", false)
	if err != nil {
		return err
	}

	src.SMB = &config.SMBConfig{
		Host:            strings.TrimSpace(host),
		Port:            port,
		Share:           strings.TrimSpace(share),
		SubPath:         strings.TrimSpace(subPath),
		Username:        strings.TrimSpace(user),
		Password:        pass,
		Domain:          strings.TrimSpace(domain),
		AudioOnly:       audioOnly,
		IncludeSidecars: includeSidecars,
	}
	return nil
}

func (r *Runner) maybeTestAndPickPlaylist(p *Prompter, store *config.Store, src *config.Source) error {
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
		saveAnyway, cErr := p.Confirm("Save this source anyway?", false)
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
			opts := make([]Option, 0, len(playlists)+1)
			opts = append(opts, Option{Value: "", Label: "All library tracks", Hint: "Sync entire library"})
			for _, pl := range playlists {
				opts = append(opts, Option{
					Value: pl.ID,
					Label: pl.Name,
					Hint:  fmt.Sprintf("%d tracks", pl.Count),
				})
			}
			picked, selErr := p.Select("Playlist filter (optional)", opts, 0)
			if selErr != nil {
				return selErr
			}
			if picked.Value != "" {
				switch src.Type {
				case config.SourceAudioStream:
					src.AudioStream.PlaylistID = picked.Value
					src.AudioStream.PlaylistName = picked.Label
				case config.SourceSubsonic:
					src.Subsonic.PlaylistID = picked.Value
					src.Subsonic.PlaylistName = picked.Label
				case config.SourceJellyfin:
					src.Jellyfin.PlaylistID = picked.Value
					src.Jellyfin.PlaylistName = picked.Label
				}
			}
		}
	}
	return nil
}
