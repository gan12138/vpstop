package provider

import (
	"testing"

	"chachanide/internal/model"
)

func TestParseTmuxPanesOutput(t *testing.T) {
	sample := "work\t0\tbot\t0\t%1\t1500\tpython3\t/srv/bot\t0\t1\nwork\t1\tsh\t0\t%2\t1600\tzsh\t/root\t0\t0\n"
	rows := ParseTmuxPanesOutput(sample)
	if len(rows) != 2 {
		t.Fatalf("expected 2 panes, got %d", len(rows))
	}
	if rows[0].SessionName != "work" || rows[0].PaneID != "%1" || rows[0].PanePID != 1500 || !rows[0].Attached {
		t.Errorf("unexpected first pane: %+v", rows[0])
	}
	if rows[1].Attached {
		t.Errorf("expected second pane detached")
	}
}

func TestParseScreenLS(t *testing.T) {
	sample := `There are screens on:
	4110.rss_sync	(12/03/2026 04:10:00 PM)	(Detached)
	4820.build_job	(12/03/2026 05:00:00 PM)	(Attached)
2 Sockets in /run/screen/S-root.`

	sessions := ParseScreenLS(sample)
	if len(sessions) != 2 {
		t.Fatalf("expected 2 screen sessions, got %d", len(sessions))
	}
	if sessions[0].PID != 4110 || sessions[0].Name != "rss_sync" || sessions[0].RawState != "Detached" {
		t.Errorf("unexpected first screen session: %+v", sessions[0])
	}
	if sessions[1].FullID != "4820.build_job" {
		t.Errorf("unexpected second FullID: %s", sessions[1].FullID)
	}
}

func TestParseSystemctlListUnits(t *testing.T) {
	sample := `caddy.service   loaded active running Caddy Web Server
* my-bot.service  loaded failed failed  Telegram Bot Daemon
● broken.service  loaded failed failed  Broken Worker`

	rows := ParseSystemctlListUnits(sample, false)
	if len(rows) != 3 {
		t.Fatalf("expected 3 units, got %d", len(rows))
	}
	if rows[0].Unit != "caddy.service" || rows[0].Description != "Caddy Web Server" {
		t.Errorf("unexpected first unit: %+v", rows[0])
	}
	if rows[1].Unit != "my-bot.service" || rows[1].ActiveState != "failed" || rows[1].Description != "Telegram Bot Daemon" {
		t.Errorf("unexpected second unit with * prefix: %+v", rows[1])
	}
	if rows[2].Unit != "broken.service" || rows[2].ActiveState != "failed" {
		t.Errorf("unexpected third unit with bullet prefix: %+v", rows[2])
	}
}

func TestParseForeverList(t *testing.T) {
	sample := `info:    Forever processes running
data:        uid  command       script                    forever pid  id logfile                 uptime
data:    [0] ab12 /usr/bin/node /srv/hooks/webhook.js     1021    1034 /root/.forever/ab12.log 0:12:34:56.789
data:    [1] cd34 /usr/bin/node /srv/worker.js --port 900 2001    2010 /root/.forever/cd34.log STOPPED
data:    [2] ef56 /usr/bin/node /srv/api.js               3001    3010 my-api /root/.forever/ef56.log 1:02:03:04.500`

	entries := ParseForeverList(sample)
	if len(entries) != 3 {
		t.Fatalf("expected 3 forever entries, got %d", len(entries))
	}
	if entries[0].UID != "ab12" || entries[0].PID != 1034 || entries[0].Stopped {
		t.Errorf("unexpected first forever entry: %+v", entries[0])
	}
	if entries[1].Script != "/srv/worker.js --port 900" || !entries[1].Stopped || entries[1].PID != 2010 {
		t.Errorf("unexpected second forever entry with args: %+v", entries[1])
	}
	if entries[2].UID != "ef56" || entries[2].Forever != 3001 || entries[2].PID != 3010 || entries[2].Script != "/srv/api.js" || entries[2].Stopped {
		t.Errorf("unexpected third forever entry with --id column: %+v", entries[2])
	}
}

func TestParsePM2JList(t *testing.T) {
	// Include simulated Node & PM2 warning lines containing '[' before JSON array
	sample := `(node:1234) [DEP0040] DeprecationWarning: The punycode module is deprecated
[PM2] Spawning PM2 daemon with pm2_home=/root/.pm2
[{"pid":6104,"name":"shortlink-api","pm_id":0,"monit":{"memory":51200000,"cpu":1.5},"pm2_env":{"status":"online","pm_exec_path":"/srv/shortlink/server.js","pm_cwd":"/srv/shortlink","pm_out_log_path":"/root/.pm2/logs/out.log","restart_time":2}}]`

	list, err := ParsePM2JList(sample)
	if err != nil {
		t.Fatalf("ParsePM2JList failed: %v", err)
	}
	if len(list) != 1 || list[0].Name != "shortlink-api" || list[0].PID != 6104 || list[0].PM2Env.Status != "online" {
		t.Errorf("unexpected pm2 result: %+v", list)
	}

	emptySample := "[PM2] Warning: something\n[]\n"
	emptyList, err := ParsePM2JList(emptySample)
	if err != nil {
		t.Fatalf("ParsePM2JList empty failed: %v", err)
	}
	if len(emptyList) != 0 {
		t.Errorf("expected empty list, got %d items", len(emptyList))
	}
}

func TestParseDockerContainers(t *testing.T) {
	sample := `[{"Id":"9c4e12ab88f0abcdef123456","Names":["/memos"],"Image":"neosmemo/memos:stable","Command":"./memos","State":"running","Status":"Up 5 days","Labels":{"com.docker.compose.project.config_files":"/srv/memos/docker-compose.yml","com.docker.compose.project.working_dir":"/srv/memos"},"Ports":[{"PrivatePort":5230,"PublicPort":5230,"Type":"tcp"}]}]`

	items, err := ParseDockerContainers([]byte(sample))
	if err != nil {
		t.Fatalf("ParseDockerContainers failed: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 container, got %d", len(items))
	}
	it := items[0]
	if it.Name != "memos" || it.Status != model.StatusRunning || it.ConfigPath != "/srv/memos/docker-compose.yml" {
		t.Errorf("unexpected docker item: %+v", it)
	}
	if len(it.Ports) != 1 || it.Ports[0] != ":5230" {
		t.Errorf("expected port :5230, got %v", it.Ports)
	}
}

func TestTmuxHelpers(t *testing.T) {
	if isInteractiveShell("") || isInteractiveShell("   ") {
		t.Errorf("expected empty string not to be interactive shell")
	}
	if !isInteractiveShell("-zsh") || !isInteractiveShell("/bin/bash") {
		t.Errorf("expected login/path shells to be recognized")
	}
	if isInteractiveShell("python3 app.py") {
		t.Errorf("expected python3 not to be interactive shell")
	}
	if got := shellQuote("my'session$1"); got != `'my'\''session$1'` {
		t.Errorf("unexpected shellQuote result: %s", got)
	}
}
