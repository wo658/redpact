---
title: 설치
description: macOS나 Linux에 Redpact를 설치하고, 최신 상태로 유지하거나, 소스에서 빌드합니다.
---

## 요구 사항

- x86-64 또는 ARM64의 macOS나 Linux
- Git
- 컨테이너 workspace나 서비스를 쓰는 테스트라면 실행 중인 Docker. 서비스 없이
  호스트에서만 도는 테스트에는 필요 없습니다.
- 작업을 맡길 코딩 에이전트: Claude Code 또는 Codex
- 로그인한 `claude` CLI. 보고서 옆의 Ask 채팅과 충돌을 해결하는 머지 에이전트처럼
  Redpact가 직접 띄우는 에이전트가 사용합니다.

`redpact doctor`는 Git, 선언한 테스트가 호출하는 프로그램, Docker, 에이전트
CLI를 확인하고 빠진 것을 설치하는 방법을 알려 줍니다.

## 설치 스크립트

```sh
curl -fsSL https://raw.githubusercontent.com/wo658/redpact/main/install.sh | sh
redpact version
```

스크립트는 시스템에 맞는 최신
[릴리스](https://github.com/wo658/redpact/releases/latest)를 내려받아 릴리스의
`checksums.txt`로 검증한 뒤 `redpact` 바이너리를 `~/.local/bin`에 설치합니다.
그 폴더가 `PATH`에 없으면 셸 프로필에 추가할 줄을 출력합니다.

다음 두 환경 변수로 동작을 바꿀 수 있습니다.

| 변수 | 기본값 | 효과 |
| --- | --- | --- |
| `REDPACT_INSTALL_DIR` | `~/.local/bin` | 설치할 폴더 |
| `REDPACT_VERSION` | `latest` | 설치할 릴리스 태그. 예: `v0.14.0`. `edge`로 두면 [`main`의 최신 빌드](#edge-빌드)를 설치 |

```sh
curl -fsSL https://raw.githubusercontent.com/wo658/redpact/main/install.sh | REDPACT_INSTALL_DIR=/usr/local/bin sh
```

설치가 끝나면 대시보드를 엽니다.

```sh
redpact open
```

`redpact open`은 백그라운드 런타임이 돌고 있지 않으면 시작하고, 브라우저에서
웹 UI를 엽니다.

## 코딩 에이전트에게 설치 맡기기

테스트할 저장소에서 연 Claude Code나 Codex에 아래 내용을 붙여 넣어도 됩니다.

```text
Install Redpact and set it up for this repository.
1. Install the app, unless `redpact version` already works:
   `curl -fsSL https://raw.githubusercontent.com/wo658/redpact/main/install.sh | sh`
   If it says its folder is not on PATH, call redpact by its full path.
2. Install the redpact plugin:
   `claude plugin install redpact --marketplace wo658/redpact --scope project`
   for Claude Code, or
   `codex plugin marketplace add wo658/redpact && codex plugin add redpact@redpact`
   for Codex.
3. Read the plugin's skills/redpact/SKILL.md and references/install.md and
   follow them from "Check the machine". Ask me before applying the settings.
```

에이전트는 위의 설치 스크립트를 실행하고 플러그인을 넣은 뒤, 컴퓨터를 점검하고
[저장소 연결](./connect.md)에서 설명하는 대로 저장소를 설정합니다.

플러그인만 넣었다면 에이전트가 앱을 직접 설치하지 않습니다.
[설치 페이지](https://redpact.dev/ko/download/)를 알려 주고, 설치가 끝나면 이어서
진행합니다.

## 업데이트

- **대시보드:** 하루에 한 번 새 릴리스를 확인하고, 있으면 사이드바에
  "Update available"을 표시합니다. Settings → Machine에서 설치합니다.
- **터미널:** `redpact update`는 최신 릴리스를 설치하고,
  `redpact update --check`는 새 릴리스가 있는지만 알려 줍니다.

실행 중인 런타임은 진행 중인 실행이 끝난 뒤 새 릴리스로 다시 시작합니다.

릴리스는 `v0.1.0`부터 SemVer를 따릅니다. 1.0 전에는 마이너 릴리스에서도 명령이나
설정이 바뀔 수 있습니다.

### edge 빌드

edge는 `main`의 최신 빌드입니다. 기능이나 버그 수정이 합쳐질 때마다 릴리스에
포함되기 전에 먼저 바뀌므로 릴리스보다 덜 안정적일 수 있습니다.
`REDPACT_VERSION`을 지정해 설치합니다.

```sh
curl -fsSL https://raw.githubusercontent.com/wo658/redpact/main/install.sh | REDPACT_VERSION=edge sh
```

edge 빌드의 버전은 `v0.2.0-edge.4`와 같은 형식입니다. 이때 대시보드와
`redpact update`는 다음 릴리스 대신 다음 edge 빌드를 알려 줍니다. 릴리스로
돌아가려면 `REDPACT_VERSION` 없이 설치 스크립트를 다시 실행합니다. 이 릴리스는
쓰던 edge 빌드보다 오래된 버전일 수 있고, 새 빌드가 쓴 데이터를 읽지 못할 수도
있습니다.

## 다른 설치 방법

### `go install`

Go 1.26.5 이상이 있다면:

```sh
go install github.com/wo658/redpact/cmd/redpact@latest
```

이 빌드에는 명령줄만 있고 대시보드는 없습니다.

### 소스에서 대시보드와 함께 빌드

Git, Go, npm이 포함된 Node.js 24가 필요합니다.

```sh
git clone https://github.com/wo658/redpact.git
cd redpact
(cd web && npm ci && npm run build)
go install -tags webdist ./cmd/redpact
```

## 데이터 폴더

Redpact는 실행 기록, 로그, 보고서, 이 컴퓨터의 설정을 `~/.redpact`에
보관합니다. 다른 폴더를 쓰려면 `REDPACT_HOME`을 설정하세요.
