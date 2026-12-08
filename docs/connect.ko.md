---
title: 저장소 연결
description: 저장소에 에이전트 skill을 설치하고, 코딩 에이전트에게 Redpact 설정을 맡깁니다.
---

저장소 연결은 두 단계입니다. 코딩 에이전트에게 Redpact를 쓰라고 알려 주는
skill을 설치하고, 에이전트에게 Redpact 설정을 요청합니다. 설정 파일을 직접 쓸
일은 없습니다. 에이전트가 제안하고, Redpact가 검사하고, 사람이 동의해야
파일이 써집니다.

## 1. skill 설치

테스트할 저장소의 체크아웃 안에서 실행합니다.

| 에이전트 | 명령 | 설치 위치 |
| --- | --- | --- |
| Claude Code | `redpact connect` | `.claude/skills/redpact/` |
| Codex | `redpact skills install --target codex --scope repo` | `.agents/skills/redpact/` |

skill 내용은 짧습니다. 에이전트에게 `redpact guide`를 실행하라고 알려 주고,
이 명령은 설치된 `redpact` 버전에 맞는 안내를 출력합니다.

`redpact skills install`로 저장소 하나가 아니라 사용자 전체에 skill을 설치할
수도 있습니다.

```sh
redpact skills install --target claude --scope user
redpact skills install --target codex --scope user
```

`--target`은 `claude`(기본값) 또는 `codex`입니다. `--scope`는 홈 폴더 아래에
설치해 모든 프로젝트에서 쓰는 `user`(기본값)와, 현재 폴더가 속한 저장소에
설치하는 `repo` 중 하나입니다.

Redpact는 자신이 쓴 skill 파일에 표시를 남기고, 그 표시가 있는 파일만
교체합니다. 다른 파일이 그 자리에 있으면 옮기거나 지운 뒤 다시 실행하세요.
skill을 직접 고쳐 쓰고 싶다면 맨 위의 표시 줄을 지우면 됩니다.

## 2. 에이전트에게 설정 요청

skill을 불러오도록 저장소에서 새 에이전트 세션을 열고, Redpact를 설정해 달라고
요청합니다. 에이전트는 `redpact guide setup`을 따라 진행합니다.

1. `redpact setup scan`이 빌드 파일에서 테스트 명령을 추측합니다.
2. 에이전트가 README, 빌드 스크립트, CI 워크플로를 읽고 제안서를 씁니다.
   단위 테스트, 통합 테스트, 린터, 타입 검사처럼 저장소가 실제로 쓰는 명령을
   담습니다.
3. `redpact setup check <file>`이 제안된 테스트를 한 번씩 실행해, 통과한 것과
   실패한 것, 실행조차 못 한 것을 알려 줍니다.
4. 에이전트가 제안서와 결과를 보여 주고 그대로 쓸지 묻습니다. 실패하는
   테스트는 사람이 동의할 때만 남습니다.
5. 동의하면 `redpact setup apply <file>`이 `.redpact/settings.json`을 씁니다.
   요청하지 않는 한 기존 설정을 덮어쓰지 않습니다.

저장소의 테스트에 데이터베이스나 브로커, 다른 저장소의 앱이 필요하다면
에이전트는 프로젝트도 설정할 수 있습니다. 프로젝트는 여러 저장소가 함께 쓰는
서비스 목록입니다. [서비스](./settings.md#서비스)를 참고하세요.

## 3. 커밋

설정 과정에서 생긴 파일을 커밋해 모든 클론과 에이전트가 쓰게 합니다.

- `.redpact/settings.json`: Redpact가 실행할 테스트
- `--scope repo`나 `redpact connect`로 설치했다면 저장소의 skill:
  `.claude/skills/redpact/` 또는 `.agents/skills/redpact/`
- 에이전트가 공유 프로젝트를 이 저장소에 저장했다면 `.redpact/stack.json`
- 직접 추가한 [에이전트 지침](./settings.md#에이전트-지침)이 있다면
  `.redpact/instructions/`

토큰이나 데이터베이스 URL 같은 로컬 값은 이 파일들에 들어가지 않고 내
컴퓨터에만 남습니다([로컬 값](./settings.md#로컬-값) 참고).

## 4. 대시보드 열기

```sh
redpact open
```

대시보드는 연결된 저장소의 worktree를 테스트 실행, 작업 보고서와 함께 Git
그래프로 보여 줍니다. 이제부터 에이전트는 자기 worktree에서 `redpact test`를
실행하고, 사람은 그 결과를 대시보드에서 검토합니다.

worktree 안에서 `redpact status`를 실행하면 설정이 되어 있는지와 다음에 할
일을 출력합니다.

대시보드는 로컬 컴퓨터를 신뢰합니다. 이 컴퓨터의 브라우저에서 로컬 보고서
링크를 열 수 있는 사람은, 다른 로컬 사용자를 포함해 누구나 그 내용을 읽을 수
있습니다.
