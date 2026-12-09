---
title: 작업 보고서와 머지
description: 에이전트가 작업 보고서를 제출하고, 사람이 Git 그래프에서 검토하고, Redpact가 브랜치를 머지하는 과정을 설명합니다.
---

worktree마다 작업 보고서가 하나씩 있습니다. 보고서는 에이전트가 쓴 작업
요약에 Redpact가 아는 사실, 곧 커밋과 바뀐 파일, 마지막 실행의 판정을 더한
것입니다. 사람은 보고서를 읽고 수정을 요청하거나 Redpact에 머지를 요청합니다.
머지를 요청하는 것이 곧 결정이며, 별도의 승인 단계는 없습니다.

## 에이전트가 보고서를 제출합니다

`redpact test --full`이 통과하면 에이전트는 테스트한 변경을 커밋하고 요약을
제출합니다.

```sh
redpact result --summary-file report.html
redpact result --summary "Stop the login redirect loop for expired sessions."
```

- 보고서는 커밋된 작업만 다룹니다. 커밋하지 않은 변경이 있으면
  `redpact result`가 거부합니다.
- 요약은 기본적으로 HTML 페이지이고, 저장소의 `report.format` 설정에 따라
  Markdown일 수도 있습니다([설정](./settings.md#보고서와-전달) 참고).
  `redpact guide report`가 에이전트에게 페이지 만드는 법을 알려 줍니다.
- 요약은 판정을 바꾸지 않습니다.
- 플래그 없이 `redpact result`를 실행하면 보고서를 JSON으로 출력합니다.
  `state`, `version`, `facts`, 열린 `changeRequests`, `delivery`가 들어
  있으며, 구조는
  [`schema/result-output.schema.json`](../schema/result-output.schema.json)에
  있습니다.

보고서 상태는 `draft`(요약 없음), `review`(검토 대기), `merging`, `merged`,
`merge_failed`, `pr_open`으로 바뀌어 갑니다.

## Git 그래프에서 검토합니다

`redpact open`을 실행하면 대시보드가 모든 worktree를 Git 그래프의 브랜치로
보여 줍니다. 각 브랜치에는 브랜치 이름과 첫 커밋의 제목이 붙습니다. 하나를
고르면 다음을 볼 수 있습니다.

- **Report:** 에이전트가 만든 페이지. 샌드박스된 프레임 안에 표시되고,
  대시보드의 밝은·어두운 테마를 따르며, 링크로 바뀐 파일을 열 수 있습니다.
- **Diff:** 파일별 변경. 탭에 더하고 뺀 줄 수가 보입니다.
- **Tests:** 실행 기록과 로그, 기준 브랜치와의 비교

### 작업에 대해 묻기

"Ask about this report"를 누르면 보고서 옆에 채팅이 열립니다. Redpact가
로그인한 `claude` CLI로 띄운 에이전트가 worktree를 읽고 질문에 답합니다. 이
에이전트는 아무것도 바꾸지 않습니다. 보고서의 새 버전이 들어오면 다음 질문은
새 버전에 대한 새 대화로 시작합니다.

### 수정 요청

브랜치 이름 옆 ⋯ 메뉴의 **Request changes…**를 누르면 변경 요청을 쓸 수
있습니다. 막힌 작업이면 메뉴에 실패한 케이스를 미리 고른 **Request a fix…**와
**Rerun tests**가 있습니다. 에이전트는 `redpact status`로 요청을 읽고, 고친
뒤 `redpact test --full`을 다시 실행하고, 새 요약을 제출합니다. 사람은 그
요약을 다시 검토합니다. Redpact가 에이전트를 깨우지는 않으므로, 에이전트
세션이 끝났다면 확인하라고 직접 알려 주세요.

## 머지를 요청합니다

보고서가 준비되면 탭 줄 끝의 **Merge**를 누릅니다. 헤더의 결정은 이 버튼
하나입니다. 막힌 작업에도 같은 버튼이 테두리로만 보입니다. 머지할지는 여전히
사람이 정합니다. 버튼 메뉴에서 작업을 전달하는 두 방법을 고를 수 있습니다.

- **Merge into `<base>` here:** Redpact가 자기 worktree에서 브랜치를 로컬로
  머지하고 기준 브랜치를 옮깁니다. 브랜치가 갈라진 뒤 기준 브랜치가 움직였다면
  머지한 코드로 기본 테스트를 먼저 실행하고, 기준 브랜치에서 통과하던 테스트를
  깨뜨리면 머지를 거부합니다.
- **Open a pull request into `origin/<base>`:** Redpact가 내 Git 자격 증명으로
  브랜치를 푸시하고, 로그인한 `gh` CLI로 pull request를 엽니다. 저장소와
  원격마다 처음 푸시하기 전에 한 번 묻습니다. 이미 `origin/<base>`를 담고 있는
  브랜치만 푸시하므로, GitHub에서 검토하는 코드가 곧 테스트한 코드입니다.

버튼이 어느 방법을 먼저 내밀지는 `delivery.how` 설정이 정합니다.

**Resolve merge conflicts automatically**를 켜 두면 충돌한 머지를 Redpact의
머지 에이전트에게 넘기고, 이 에이전트가 Redpact의 머지 worktree에서 충돌을
해결합니다. 해결하지 못하거나 충돌하지 않은 파일까지 바꾸면 아무것도 머지하지
않습니다.

머지는 사람이 읽은 커밋과 보고서 버전에 묶입니다. 머지를 기다리는 동안
에이전트가 다시 커밋하거나 새 요약이 들어오면 아무것도 머지하지 않고 보고서에
그 사실을 표시합니다.

### 머지가 실패하면

머지가 실패하면 기준 브랜치에는 아무것도 들어가지 않습니다. 보고서는 충돌,
머지로 깨진 테스트, 계속 움직이는 기준 브랜치처럼 실패한 이유를 보여 줍니다.
충돌이나 깨진 테스트라면 Redpact가 브랜치의 에이전트에게 변경 요청을 엽니다.
에이전트는 기준 브랜치를 머지해 들여오고, 깨진 것을 고친 뒤 새 요약을 제출해
다시 검토를 받습니다.

## Git에 쓰는 주체

에이전트를 대신해 Git에 쓰는 것은 Redpact뿐입니다. 작업한 에이전트는 자기
worktree에 커밋하고 보고서를 제출할 뿐, 머지나 푸시는 하지 않습니다. Ask와
머지 충돌 해결을 위해 Redpact가 띄우는 에이전트는 CLI의 샌드박스 안에서
실행되며, 샌드박스 우회 플래그를 받지 않습니다.

머지가 끝나면 Redpact가 worktree의 workspace 세션과 서비스를 정리합니다.
