---
title: 저장소 연결
description: 저장소에 에이전트 skill을 설치하고, 코딩 에이전트에게 Redpact 설정을 맡깁니다.
---

저장소 연결은 두 단계입니다. 코딩 에이전트에게 Redpact를 쓰라고 알려 주는
skill을 설치하고, 에이전트에게 Redpact 설정을 요청합니다. 설정 파일을 직접 쓸
일은 없습니다. 에이전트가 제안하고, Redpact가 검사하고, 사람이 동의해야
파일이 써집니다.

## 1. skill 설치

skill은 이 저장소의 마켓플레이스에 있는 `redpact` 플러그인으로 배포됩니다.
테스트할 저장소의 체크아웃 안에서 명령을 실행합니다.

| 에이전트 | 명령 | 기록되는 곳 |
| --- | --- | --- |
| Claude Code | `claude plugin install redpact --marketplace wo658/redpact --scope project` | `.claude/settings.json` |
| Codex | `codex plugin marketplace add wo658/redpact && codex plugin add redpact@redpact` | `~/.codex/config.toml` |

Claude Code 세션 안에서는 `/plugin install redpact --marketplace wo658/redpact`로
같은 일을 합니다. 저장소 하나가 아니라 사용자 전체에 설치하려면
`--scope user`를 씁니다. Codex는 플러그인을 사용자 단위로만 설치합니다.
저장소 하나에만 Codex용 skill을 두려면 그 저장소에서
`npx skills add wo658/redpact --skill redpact -a codex`를 실행합니다. 이 명령은
`.agents/skills/redpact/`에 파일을 쓰고 Node.js가 필요합니다. 둘 다 쓸 수 없다면
[`plugin/skills/redpact`](https://github.com/wo658/redpact/tree/main/plugin/skills/redpact)
폴더를 `.claude/skills/redpact/`나 `.agents/skills/redpact/`에 직접 복사하세요.

skill에는 안내만 들어 있고, 실제 일은 Redpact 앱이 합니다. 커밋된 skill만 받은
팀원의 컴퓨터처럼 앱이 없는 곳에서는, 그 팀원이 [앱을 설치](./installation.md)할
때까지 에이전트가 앱이 없다고 알리고 프로젝트의 테스트 명령을 씁니다.

에이전트가 Redpact와 일하며 따를 안내는 모두 skill에 있고, CLI는 사실과 오류
코드만 돌려줍니다. 응답 형태에는 계약 번호가 있습니다. skill은 자신이 맞춰
쓰인 번호를 적어 두고, `redpact context`는 설치된 바이너리의 번호를 출력합니다.
둘이 다르면 에이전트가 plugin과 Redpact(`redpact update`) 중 무엇을 업데이트할지
알려 줍니다. Redpact는 저장소의 skill을 쓰거나 교체하지 않습니다.

저장소에서 `redpact connect`를 실행하면 Claude Code용 skill과 설정이 있는지
알려 주고, skill을 설치하는 명령을 보여 줍니다. 대시보드의 Settings › Agents에
있는 Redpact skill 묶음은 코딩 에이전트마다 내게 설치되어 있는지 알려 주고, 없으면
설치 명령을 보여 줍니다.

## 2. 에이전트에게 설정 요청

skill을 불러오도록 저장소에서 새 에이전트 세션을 열고, Redpact를 설정해 달라고
요청합니다. 에이전트는 skill의 setup 안내를 따라 진행합니다.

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
- 저장소에 설치했다면 그 skill: Claude Code 플러그인은 `.claude/settings.json`,
  그 밖에는 `.agents/skills/redpact/`. 그러면 Claude Code가 저장소를 여는
  모든 사람에게 플러그인 설치를 권합니다.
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

worktree 안에서 `redpact status`를 실행하면 설정이 되어 있는지와 작업 보고서의
상태를 출력합니다.

대시보드는 로컬 컴퓨터를 신뢰합니다. 이 컴퓨터의 브라우저에서 로컬 보고서
링크를 열 수 있는 사람은, 다른 로컬 사용자를 포함해 누구나 그 내용을 읽을 수
있습니다.
