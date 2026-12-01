package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"cymatic-sync/internal/config"
	"cymatic-sync/internal/updater"
)

func (r *Runner) runUpdate(rest []string) int {
	checkOnly := false
	yes := false
	preSet := false
	includePrereleases := false

	for _, a := range rest {
		switch strings.ToLower(a) {
		case "-c", "--check":
			checkOnly = true
		case "--prerelease", "--prereleases":
			preSet = true
			includePrereleases = true
		case "-y", "--yes":
			yes = true
		default:
			if strings.HasPrefix(a, "-") {
				r.printUsageError(fmt.Sprintf("unknown flag %q for update", a))
			} else {
				r.printUsageError(fmt.Sprintf("unexpected argument %q for update", a))
			}
			return 2
		}
	}

	if !preSet {
		if store, err := config.OpenStore(r.ConfigDir); err == nil {
			includePrereleases = store.Settings().IncludePrereleases
		}
	}

	if r.CheckUpdate == nil {
		_, _ = fmt.Fprintln(r.Err, "Error: updater is not configured")
		return 1
	}

	p := r.prompter()
	p.Intro("AudioSync Update", "v"+r.effectiveVersion())
	p.StepInfo("Checking for updates...")

	ctx, cancel := r.newTimeoutCtx(30 * time.Second)
	st, err := r.CheckUpdate(ctx, includePrereleases)
	cancel()
	if err != nil {
		p.Error(err.Error())
		p.Cancel("Update check failed.")
		return 1
	}

	if !st.UpdateAvailable {
		p.Outro(fmt.Sprintf("AudioSync v%s is up to date.", st.CurrentVersion))
		return 0
	}

	p.Success(fmt.Sprintf("Update available: v%s -> v%s", st.CurrentVersion, st.LatestVersion))
	if st.PublishedAt != "" {
		p.StepInfo("Published: " + st.PublishedAt)
	}
	if notes := summarizeReleaseNotes(st.ReleaseNotes, 12); len(notes) > 0 {
		p.writeLine(p.rail())
		for _, line := range notes {
			p.StepInfo(line)
		}
	}
	p.writeLine(p.rail())

	if checkOnly {
		if st.CanAutoInstall {
			p.StepInfo("Run 'audiosync update' to download and install.")
		} else if st.DownloadURL != "" {
			p.StepInfo("Download: " + st.DownloadURL)
		} else if st.ReleaseURL != "" {
			p.StepInfo("Release: " + st.ReleaseURL)
		}
		p.Outro(fmt.Sprintf("AudioSync v%s is available.", st.LatestVersion))
		return 0
	}

	if !st.CanAutoInstall || r.InstallUpdate == nil {
		if st.AssetName != "" {
			p.StepInfo("Package: " + st.AssetName)
		}
		if st.DownloadURL != "" {
			p.StepInfo("Download: " + st.DownloadURL)
		} else if st.ReleaseURL != "" {
			p.StepInfo("Release: " + st.ReleaseURL)
		}
		p.Outro("Self-install is not available for this build; download the release above.")
		return 0
	}

	if !yes {
		r.prepareInteractive()
		defer pauseBeforeExitOnOwnConsole()
		p = r.prompter()

		ok, cErr := p.Confirm(fmt.Sprintf("Install AudioSync v%s now?", st.LatestVersion), true)
		if cErr != nil {
			if errors.Is(cErr, ErrCancelled) {
				p.Cancel("Update cancelled.")
				return 130
			}
			p.Error(cErr.Error())
			p.Cancel("Update aborted.")
			return 1
		}
		if !ok {
			p.Cancel("Update cancelled.")
			return 130
		}
	}

	outFile, isFile := r.Out.(*os.File)
	ttyProgress := isFile && isTTYFile(outFile) && enableVTFile(outFile)
	lastPct := -1

	p.StepInfo("Downloading update...")
	instCtx, instCancel := r.newTimeoutCtx(10 * time.Minute)
	finalState, instErr := r.InstallUpdate(instCtx, func(s updater.UpdateState) {
		if s.Status != updater.StatusDownloading {
			return
		}
		if s.ProgressPct == lastPct && s.TotalBytes > 0 {
			return
		}
		lastPct = s.ProgressPct
		var msg string
		if s.TotalBytes > 0 {
			msg = fmt.Sprintf("Downloading... %d%% (%s / %s)", s.ProgressPct, formatBytes(uint64(s.DownloadedBytes)), formatBytes(uint64(s.TotalBytes)))
		} else {
			msg = fmt.Sprintf("Downloading... %s", formatBytes(uint64(s.DownloadedBytes)))
		}
		if ttyProgress {
			_, _ = fmt.Fprintf(r.Out, "\r\x1b[2K%s  %s", p.rail(), p.theme.dim(msg))
		}
	})
	instCancel()
	if ttyProgress && lastPct >= 0 {
		_, _ = fmt.Fprint(r.Out, "\r\x1b[2K")
	}

	if instErr != nil {
		p.Error(instErr.Error())
		p.Cancel("Update failed.")
		return 1
	}

	ver := finalState.LatestVersion
	if ver == "" {
		ver = st.LatestVersion
	}
	p.Outro(fmt.Sprintf("Updated AudioSync to v%s.", ver))
	return 0
}

func summarizeReleaseNotes(notes string, maxLines int) []string {
	if strings.TrimSpace(notes) == "" || maxLines <= 0 {
		return nil
	}
	var out []string
	for _, raw := range strings.Split(notes, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		out = append(out, line)
		if len(out) >= maxLines {
			out = append(out, "...")
			break
		}
	}
	return out
}
