---
title: 설정
description: .redpact/settings.json에 무엇을 선언하는지, 테스트가 쓰는 서비스, 로컬 값, 직접 추가하는 에이전트 지침을 설명합니다.
---

저장소의 Redpact 설정은 저장소 루트의 `.redpact/settings.json`에 두고
커밋합니다. 코딩 에이전트가 `redpact setup`으로 씁니다. Redpact가 한 번 실행해
보고 사람이 동의한 뒤에만 써집니다([저장소 연결](./connect.md) 참고). 직접 읽고
고칠 수도 있지만, 안전하게 바꾸려면 에이전트에게 맡겨 `redpact setup check`로
결과를 실행해 보게 하세요.

이 문서는 개념을 설명합니다. 전체 키와 타입, 기본값은 JSON Schema
[`schema/settings.schema.json`](../schema/settings.schema.json)에 있으며,
`redpact schema settings`가 설치된 버전의 스키마를 출력합니다. 편집기 자동
완성을 쓰려면 저장한 사본을 편집기에 지정하세요. 모르는 키는 거부되며, 설치된
바이너리가 출력하는 스키마가 그 버전이 지원하는 내용 그대로입니다.

## 간단한 예

```json
{
  "tests": {
    "unit": {"mode": "in-process", "command": "go test ./..."},
    "lint": {"mode": "in-process", "command": "golangci-lint run ./..."},
    "db": {
      "mode": "in-process",
      "command": "./gradlew integrationTest --console=plain",
      "uses": ["mysql"],
      "results": {"format": "junit", "path": "build/test-results/integrationTest/*.xml"},
      "timeout": "10m"
    }
  },
  "default": ["unit", "lint", "db"],
  "workspace": {"image": "eclipse-temurin:21-jdk", "cache": ["/root/.gradle"]}
}
```

## 테스트

`tests`는 이름과 검사를 짝지은 목록입니다. 이름은 사람과 에이전트가 알아보기
위한 표시일 뿐입니다. 통과하면 0으로 끝나는 것이라면 테스트, 린터, 포매터,
빌드 무엇이든 넣을 수 있습니다.

- `command`는 `dir`(기본값은 worktree 루트)에서 실행하는 셸 명령입니다.
  종료 코드 0은 통과, 그 밖의 코드는 실패이므로 실패하면 0이 아닌 코드로
  끝나게 쓰세요. `|| true`는 쓰지 말고, 마지막 명령의 결과만 알려 주는
  `| tee` 같은 파이프도 피하세요.
- `mode`는 `in-process`(테스트가 코드를 직접 호출) 또는
  `out-of-process`(Redpact가 앱을 띄우고 테스트가 바깥에서 접근)입니다. 늘
  적어 주세요.
- `timeout`이 지나면 명령과 그 명령이 띄운 모든 프로세스를 멈춥니다. 기본값은
  30분입니다.
- `paths`는 테스트가 검사하는 파일의 glob 목록입니다. 바뀐 파일 중 맞는 것이
  없으면 `redpact test`는 그 테스트를 건너뜁니다.
- `changeCommand`는 `redpact test`에서 `command` 대신 실행됩니다. 프로젝트의
  도구가 변경에 닿는 케이스만 돌리게 할 때 씁니다. `redpact test --full`은
  언제나 `command`를 실행합니다.
- `results`는 명령이 케이스별 결과(`junit`, `go-json`, `vitest-json`)를 쓰는
  위치입니다. 실패한 케이스의 이름을 알려 주고 케이스 단위로 비교합니다.
  결과 파일은 통과 여부를 바꾸지 않습니다.
- `env.passthrough`와 `env.set`은 기본 허용 목록 외의 환경 변수를 더합니다.

`default`는 이름 없이 실행할 때 돌릴 테스트 목록입니다. 없으면 모든
in-process 테스트가 기본 테스트입니다.

모든 명령은 `REDPACT_SCOPE`(`change`, `full`, `named`), `REDPACT_BASE`(브랜치가
기준 브랜치에서 갈라진 커밋), `REDPACT_CHANGED_FILES`(바뀐 경로를 담은 파일)도
받습니다.

## workspace: 호스트 또는 컨테이너

`workspace`는 테스트를 어디서 실행할지 정합니다.

- 객체로 쓰면 모든 테스트를 `image`의 컨테이너 안, worktree에 딸린 workspace
  볼륨에서 실행합니다. worktree 파일은 바뀐 부분만 `/workspace`로 동기화되어
  빌드 결과가 실행 사이에 남습니다. `cache`는 `/root/.gradle` 같은 경로를
  저장소의 worktree들이 함께 쓰는 볼륨에 보관하고, `include`는 Git이 무시하지만
  테스트에 필요한 파일을 복사하며, `docker: true`는 테스트가 직접 컨테이너를
  띄울 수 있게 합니다.
- `null`이면 테스트를 이 컴퓨터에서 실행합니다.

새로 설정할 때 `workspace`를 비워 두면 빌드 파일을 보고 이미지를 골라
저장합니다. 기본값(`keep: "session"`)에서는 실행이 끝나도 workspace와 서비스
컨테이너가 남아 검토하는 사람이 쓸 수 있습니다. `idle`(기본 10분, 최소 5분) 동안
쓰지 않으면 멈추고, 다음 실행 때 다시 시작합니다. 쉬는 컨테이너가 있는지는
5분마다 확인합니다. 테스트를 실행하지 않고 멈춘 서비스를 쓰려면 worktree의 Overview에서 Services 옆 **Start**를 누릅니다.
데이터를 그대로 둔 채 시작하며, 호스트 포트가 바뀔 수 있어 새 주소를 화면에
보여 줍니다. 주소를 누르면 웹 서비스는 브라우저로, MySQL · PostgreSQL · Redis ·
MongoDB 포트는 컴퓨터에 설치된 클라이언트로 엽니다. `keep: "run"`이면 실행이
끝날 때마다 지웁니다. `redpact release`로 worktree의 컨테이너와 볼륨을 미리 지울
수 있습니다.

## 서비스

데이터베이스, 브로커, 앱이 필요한 테스트는 `uses`에 이름을 적습니다.

```json
"uses": ["mysql", "api", "llm=mock"]
```

`redpact test`는 명령 전에 테스트가 지정한 서비스를 띄우고, 각 서비스의 주소를
`MYSQL_HOST`, `MYSQL_PORT`, 앱이라면 `API_URL` 같은 변수로 넘깁니다.
`name=variant`는 외부 서비스의 변형 하나를 고릅니다.

이름은 **프로젝트**에서 옵니다. 프로젝트는 여러 저장소와, 그 저장소의 테스트
어디서든 지정할 수 있는 서비스 목록 하나로 이루어집니다. 서비스는 저장소에
이미 있는 Compose 파일, 이미지, Redpact가 띄우지 않는 외부 주소, 저장소의 앱
중 하나에서 옵니다. 에이전트가 `redpact project scan`, `check`, `apply`로
설정하고, `redpact project save <name>`이 커밋할 `.redpact/stack.json`을
씁니다. 목록 형식은
[`schema/stack.schema.json`](../schema/stack.schema.json)에
있습니다(`redpact schema stack`).

다른 테스트가 앱을 필요로 하는 저장소는 설정의 `app`에 앱을 빌드하고 띄우는
방법을 적습니다. 컨테이너 서비스는 `snapshot`으로 미리 채운 데이터에서 시작할
수 있습니다. 둘 다 redpact skill에 설명이 있습니다.

### worktree 앱

설정에 `app`과 `workspace`가 모두 있는 저장소는 worktree의 파일로도 앱을 띄울 수
있습니다. 합치기 전에 변경을 직접 써 볼 때 씁니다. worktree Overview의 **App**에서
**Start**를 누릅니다. Redpact는 커밋 여부와 상관없이 지금 파일을 `workspace`
이미지의 컨테이너에 복사하고, 앱을 빌드해 띄운 뒤 주소를 보여 줍니다.
**Restart**를 누르면 그때의 파일로 다시 띄웁니다. 앱은 worktree의 테스트가 유지하는
서비스와 데이터를 함께 씁니다. 전체 테스트를 실행하면 그 서비스가 새로 시작되므로,
그 뒤에는 앱을 **Restart**하세요. 앱을 띄우거나 테스트를 마지막으로 돌린 지 한
시간이 지나면 멈추고, worktree의 다른 컨테이너와 함께 지워집니다.

### 기준 브랜치 앱

설정에 `app`과 `workspace`가 모두 있는 저장소는 기준 브랜치 끝 커밋의 앱을
계속 띄워 둘 수 있습니다. 변경과 비교하거나 리뷰 전에 앱을 직접 볼 때 씁니다.
**Infrastructure → Services**에서 앱 줄의 **Start base app**을 누르거나,
저장소의 아무 worktree에서 `redpact app start`를 실행해 시작합니다.
`redpact app`은 상태와 주소를 출력하고, `redpact app stop`은 앱을 멈춥니다.

Redpact는 기준 브랜치의 `workspace` 이미지로 컨테이너를 띄우고, 기준 브랜치의
`app` 설정으로 앱을 빌드하고 실행하며, 프로젝트 항목의 `uses`에 적힌 서비스를
옆에 함께 띄웁니다. 앱은 `PORT`(컨테이너 안에서 8080)로 받고, 이 컴퓨터의 빈
포트로 공개됩니다. 기준 브랜치가 움직이면 실행 중인 앱 옆에서 새 끝 커밋을
준비하고, 새 앱이 응답하면 바꿔 끼웁니다. 실패한 커밋은 이전 앱을 그대로 두고
이유를 보여 줍니다. 누군가 멈추기 전까지는 runtime이 다시 시작해도 앱이 다시
뜹니다.

## 로컬 값

데이터베이스 URL이나 API 키처럼 컴퓨터마다 다른 값은 저장소에 넣지 않습니다.
다음 명령으로 보관합니다.

```sh
redpact env set DATABASE_URL     # 값은 표준 입력에서 읽습니다
redpact env list                 # 이름만 출력합니다
redpact env unset DATABASE_URL
```

대시보드의 Settings › Environment에서도 같은 일을 합니다. 이름을 보여 주고 값을
설정하거나 지웁니다. 값은 끝 네 글자까지만 보이게 가려져 있고(짧은 값은 모두
가립니다), **Show**를 누를 때만 보입니다. **Copy**는 값을 펼치지 않고
복사합니다.

저장소의 모든 테스트가 이 값을 받고, `env.set`이 이 값보다 우선하며, 로그에는
값이 `***`로 표시됩니다. [기준 브랜치 앱](#기준-브랜치-앱)과
[worktree 앱](#worktree-앱)도 `build`와 `command`를
실행할 때 이 값을 받습니다. 이때는 서비스가 넘기는 값, `app.env`, 프로젝트
항목의 `env`가 이 값보다 우선합니다. 실행 중인 앱은 시작할 때 받은 값을 계속
쓰므로, 값을 바꿨다면 앱을 멈췄다가 다시 시작하세요. 에이전트는 이 값을 설정하거나 읽지 않습니다. 변수가
없어 테스트가 실패하면 에이전트는 변수 이름을 알려 주고 `redpact env set`을
직접 실행해 달라고 요청합니다.

## 기준 브랜치

기준 브랜치는 작업을 합칠 브랜치입니다. Redpact는 실패를 이 브랜치와 비교하고,
이 브랜치에서 갈라진 뒤 바뀐 파일로 변경이 건드리는 테스트를 고르고, merge를
이 브랜치에 맞춰 확인하고, 다른 저장소의 앱을 이 브랜치의 코드로 실행합니다.
같은 저장소를 쓰는 사람마다 합치는 브랜치가 다를 수 있어서
`.redpact/settings.json`에는 넣지 않습니다.

따로 고르지 않으면 Redpact는 `origin/HEAD`가 가리키는 브랜치, `main`,
`master`, 메인 worktree가 checkout한 브랜치 순서로 정합니다. 직접 고르려면
대시보드의 Settings에서 General을 열고 저장소 옆에서 브랜치를 고릅니다.
Automatic을 고르면 다시 자동으로 정합니다. 고른 값은 저장소의 Git 설정에
`redpact.base`로 이 컴퓨터에만 남으므로, `git config redpact.base develop`도
같은 일을 합니다. 고른 브랜치가 나중에 지워져도 다른 브랜치를 고를 때까지
그대로 기준 브랜치로 남습니다. Redpact는 고른 값을 추측한 값으로 바꾸지 않고,
그때까지 실행은 비교할 대상 없이 진행됩니다.

## 보고서와 전달

검토 방식을 정하는 설정이 두 가지 더 있습니다.

- `report`는 에이전트가 보고서를 쓸 언어 `language`(`en`, `ko` 같은 BCP 47
  태그), 형식 `format`(기본값 `html`, `markdown`, `any`), HTML 보고서용
  `style` 파일을 정합니다.
- `delivery.how`는 대시보드가 먼저 내미는 방법을 정합니다. `merge`(기본값)는
  로컬에서 머지하고, `pr`은 브랜치를 푸시한 뒤 로그인한 `gh` CLI로 GitHub에
  pull request를 엽니다.
- `delivery.conflicts`는 머지하려고 Redpact의 머지 에이전트가 코드를 쓴 뒤에
  어떻게 할지 정합니다. `merge`(기본값)는 테스트를 통과하면 바로 머지하고,
  `review`는 그 머지를 작업 브랜치에 올려 두고 사람이 읽을 때까지 기다립니다.
  [충돌을 어떻게 해결했는지 검토하기](reports.ko.md#충돌을-어떻게-해결했는지-검토하기)를
  참고하세요.

둘 다 `~/.redpact/config.json`에 적어 이 컴퓨터의 모든 저장소에 적용할 수도
있습니다([`schema/config.schema.json`](../schema/config.schema.json),
`redpact schema config`). 저장소
설정에 적은 키가 우선합니다. 여러 사람이 쓰는 저장소라면 `report`를 비워 두어
읽는 사람이 각자 고르게 하세요.

## 에이전트 지침

에이전트는 redpact skill에서, Redpact가 띄우는 에이전트는 프롬프트와 같은
skill에서 Redpact 사용법을 배웁니다. `redpact context`는 실행한 worktree에
적용되는 지침을 출력합니다. 글을 쓸 언어처럼 직접 지침을 더하고 싶다면 다음
폴더에 Markdown 파일을 두세요.

- `~/.redpact/instructions/`: 이 컴퓨터의 모든 저장소에 적용
- 저장소의 `.redpact/instructions/`: 커밋해서 그 저장소에서 일하는 모든
  사람에게 적용

각 폴더의 `.md` 파일을 이름 순서로 읽어 Redpact의 안내 뒤에 붙이며, 저장소의
지침은 내 지침 뒤에 옵니다. 일하는 방식과 글쓰기에서는 Redpact의 안내보다
우선하지만, 테스트와 머지에 관한 Redpact의 규칙을 대신하지는 않습니다.
Redpact가 띄우는 에이전트에게는 저장소의 메인 worktree에 있는 지침을 쓰므로,
검토받는 작업이 검토하는 에이전트에게 지시할 수 없습니다.
