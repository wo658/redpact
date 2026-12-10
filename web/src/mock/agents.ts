import type { AgentItem, AgentLimits, AgentRecord } from "../api/types";

// Agents Redpact started before the page opened, newest first, with what
// each said: a merge agent resolving a conflict now, ask agents that
// answered, one that ran out of turns, a merge agent Redpact stopped at its
// time limit and one whose CLI was not signed in. `ago` turns minutes into a
// time. The running one stops when asked.
export function seedAgentRuns(ago: (min: number) => string): { records: AgentRecord[]; outputs: Map<string, AgentItem[]> } {
  const base = { cli: "claude", signIn: "login" } as const;
  const ask = (id: string, checkoutId: string, from: number, to: number, message: string, exitCode = 0): AgentRecord => ({
    ...base,
    id,
    checkoutId,
    role: "ask",
    state: exitCode === 0 ? "exited" : "failed",
    startedAt: ago(from),
    endedAt: ago(to),
    exitCode,
    session: `session-${id}`,
    message,
    reportVersion: 1,
  });
  const records: AgentRecord[] = [
    { ...base, id: "merge-seed-1", checkoutId: "co-5", role: "merge", state: "running", startedAt: ago(4), endedAt: null, exitCode: null },
    ask("ask-seed-2", "co-2", 7, 5.6, "Would an idempotency key fix both failing tests?"),
    ask("ask-seed-1", "co-1", 9, 8.4, "Does the refund keep the original payment's currency?"),
    ask("ask-seed-3", "co-7", 14, 13.1, "Why did the api tests not run?"),
    ask("ask-seed-4", "co-6", 26, 21, "List every caller that still reads users through UserRepository.", 1),
    {
      ...base,
      id: "merge-seed-3",
      checkoutId: "co-4",
      role: "merge",
      state: "failed",
      startedAt: ago(76),
      endedAt: ago(46),
      exitCode: null,
    },
    {
      ...base,
      id: "merge-seed-2",
      checkoutId: "co-4",
      role: "merge",
      state: "not_signed_in",
      startedAt: ago(80),
      endedAt: ago(79.8),
      exitCode: 1,
    },
  ];
  const text = (t: string): AgentItem => ({ kind: "text", text: t });
  const tool = (name: string, t: string): AgentItem => ({ kind: "tool", tool: name, text: t });
  const outputs = new Map<string, AgentItem[]>([
    [
      "merge-seed-1",
      [
        text("Merging feat/coupon-api into main: conflict in src/orders/CheckoutService.kt"),
        tool("Bash", "git status --short"),
        tool("Bash", "git diff --name-only --diff-filter=U"),
        tool("Bash", "git show :2:src/orders/CheckoutService.kt"),
        tool("Bash", "git show :3:src/orders/CheckoutService.kt"),
        tool("Bash", "git log --oneline main -3 -- src/orders/CheckoutService.kt"),
        text(
          "main changed checkout() to take a Basket instead of a list of lines (Export orders as CSV). The branch adds the coupon step to the old signature. Both changes are needed: keep main's Basket and apply the coupon to basket.subtotal.",
        ),
        tool("Read", "src/coupons/CouponService.kt"),
        tool("Grep", "fun apply\\(.*Coupon"),
        tool("Read", "src/orders/Basket.kt"),
        tool("Edit", "src/orders/CheckoutService.kt"),
        tool("Bash", "git diff src/orders/CheckoutService.kt"),
        text("Resolved: the coupon now applies to basket.subtotal before tax. Checking the coupon tests still compile against Basket."),
        tool("Grep", "checkout\\(listOf"),
        tool("Edit", "src/test/coupons/CouponCheckoutTest.kt"),
        tool("Bash", "git add src/orders/CheckoutService.kt src/test/coupons/CouponCheckoutTest.kt"),
      ],
    ],
    [
      "ask-seed-2",
      [
        tool("Read", "src/payments/PaymentClient.kt"),
        tool("Read", "src/payments/RetryPolicy.kt"),
        tool("Grep", "capture_is_idempotent|checkout_with_slow_gateway"),
        tool("Read", "src/test/payments/PaymentClientTest.kt"),
        tool("Read", "src/test/orders/OrderApiTest.kt"),
        text(
          "Yes, both. PaymentClientTest.capture_is_idempotent sends the same order twice and expects one charge. With an Idempotency-Key of the order id, the gateway mock answers the second capture with the first one's result. OrderApiTest.checkout_with_slow_gateway fails on the second charge the retry makes. The same key makes the retry return the first charge, so the order shows one. PaymentClient.capture (line 41) builds the request; the key would be one header there. The gateway mock already honours the header, so no test needs to change.",
        ),
      ],
    ],
    [
      "ask-seed-1",
      [
        tool("Grep", "currency"),
        tool("Read", "src/orders/RefundService.kt"),
        tool("Read", "src/payments/PaymentClient.kt"),
        tool("Read", "db/migration/V14__refund.sql"),
        text(
          "Yes. RefundService copies the currency from the original payment and never converts it: refund rows store currency next to amount_cents (V14__refund.sql), filled from payment.currency; PaymentClient.refund sends that currency to the gateway, so a EUR capture is refunded in EUR; the 422 check compares amounts in the payment's currency only, so no rate is involved. RefundApiTest has no case in another currency; every test order is in KRW.",
        ),
      ],
    ],
    [
      "ask-seed-3",
      [
        tool("Read", "build.gradle.kts"),
        tool("Grep", "mock-gateway"),
        tool("Bash", "git ls-files -s infra/mock-gateway/start.sh"),
        tool("Bash", "git log --oneline -2 -- infra/mock-gateway/start.sh"),
        text(
          "The api command stopped at once with exit 126. apiTest starts the payment mock through infra/mock-gateway/start.sh, and the shell could not execute it. git ls-files shows the script as 100644 on this branch; on main it is 100755. The first commit (Stock alert subscriptions) rewrote it from an editor that dropped the mode. The unit tests ran because they do not start the mock. `git update-index --chmod=+x infra/mock-gateway/start.sh` and a commit would bring it back.",
        ),
      ],
    ],
    [
      "ask-seed-4",
      [
        tool("Grep", "UserRepository"),
        tool("Read", "src/auth/LoginService.kt"),
        tool("Read", "src/users/UserRepository.kt"),
        tool("Grep", "userRepository\\."),
        tool("Read", "src/orders/OrderController.kt"),
        tool("Read", "src/admin/UserAdminController.kt"),
        tool("Grep", "findByEmail|findAllActive"),
        tool("Read", "src/notifications/DigestJob.kt"),
        tool("Read", "src/coupons/CouponService.kt"),
        tool("Grep", "UserRepository\\("),
        text(
          "UserRepository is still read in LoginService, OrderController, UserAdminController and DigestJob; CouponService builds its own UserRepository in a test helper, so the callers through the helper still need to be followed before the list is complete.",
        ),
        { kind: "error", text: "Reached max turns (40)" },
      ],
    ],
    [
      "merge-seed-3",
      [
        text("Merging chore/upgrade-spring into main: conflicts in build.gradle.kts, src/main/kotlin/config/SecurityConfig.kt"),
        tool("Bash", "git diff --name-only --diff-filter=U"),
        tool("Bash", "git show :3:build.gradle.kts"),
        tool("Edit", "build.gradle.kts"),
        tool("Bash", "git show :2:src/main/kotlin/config/SecurityConfig.kt"),
        tool("Bash", "git show :3:src/main/kotlin/config/SecurityConfig.kt"),
        text(
          "main added a rate-limited /login filter to the WebSecurityConfigurerAdapter the branch removes. Porting it to a SecurityFilterChain bean needs the filter's order relative to the new defaults.",
        ),
        tool("Read", "src/auth/LoginRateLimitFilter.kt"),
        tool("Edit", "src/main/kotlin/config/SecurityConfig.kt"),
        tool("Bash", "./gradlew compileKotlin --offline"),
        text("compileKotlin fails: LoginRateLimitFilter extends GenericFilterBean from javax.servlet, gone in Spring Boot 4."),
        tool("Edit", "src/auth/LoginRateLimitFilter.kt"),
        tool("Bash", "./gradlew compileKotlin --offline"),
        tool("Bash", "./gradlew test --tests '*Security*' --offline"),
      ],
    ],
    [
      "merge-seed-2",
      [
        {
          kind: "error",
          text: "Invalid API key · Please run /login · the claude CLI on the runtime's PATH is not signed in, so the merge agent for chore/upgrade-spring stopped before its first turn",
        },
      ],
    ],
  ]);
  return { records, outputs };
}

const gitReads = ["Bash(git diff:*)", "Bash(git status:*)", "Bash(git log:*)", "Bash(git show:*)"];
const fileTools = ["Read", "Grep", "Glob", "Edit", "Write", ...gitReads];

// What GET /api/v1/agentLimits answers: agent.LimitsOf for every role, fixed
// by the build.
export const mockAgentLimits: AgentLimits = {
  harness: "claude",
  timeoutMinutes: 30,
  unreadable: ["~/.ssh", "~/.aws", "~/.config/gh", "~/.gnupg", "~/.docker"],
  dataFolderUnreadable: true,
  roles: [
    { role: "merge", writes: "worktree", tools: fileTools, denied: ["WebFetch", "WebSearch"], network: "none" },
    {
      role: "ask",
      writes: "nothing",
      tools: ["Read", "Grep", "Glob", ...gitReads],
      denied: ["WebFetch", "WebSearch", "Edit", "Write", "NotebookEdit"],
      network: "none",
    },
  ],
};

// validToken mirrors agent.CheckToken: only the shape is checked.
export function validToken(token: string): boolean {
  return token !== "" && token.length <= 4096 && !/[\s\p{Cc}]/u.test(token);
}
