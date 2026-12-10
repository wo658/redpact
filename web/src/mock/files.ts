import type { FileChange } from "../api/types";

// Generates plausible file contents for the mock so the review screen has real
// diffs. Added and removed lines never equal a kept line, so a line diff of
// the result has exactly the requested insertions and deletions.

type Templates = { header: string[]; kept: string[]; footer: string[]; add: string[]; del: string[] };

const title = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

function templates(path: string): Templates {
  const file = path.split("/").pop()!;
  const stem = file.replace(/\..*$/, "").replace(/^V\d+__/, "");
  const dir = path.split("/").slice(-2, -1)[0] ?? "app";
  const fill = (lines: string[]) =>
    lines.map((l) => l.replaceAll("{Stem}", title(stem)).replaceAll("{stem}", stem).replaceAll("{dir}", dir));

  if (file.endsWith(".sql")) {
    return {
      header: fill(["-- {stem}"]),
      kept: [],
      footer: [],
      add: fill([
        "create table {stem}_{n} (",
        "    id bigint primary key auto_increment,",
        "    order_id bigint not null references orders(id),",
        "    amount_cents bigint not null check (amount_cents > 0),",
        "    created_at timestamp not null default current_timestamp",
        ");",
      ]),
      del: fill(["drop index idx_{stem}_{n};"]),
    };
  }
  if (file.endsWith(".yml")) {
    return {
      header: ["payment:", "  gateway:", "    url: ${PAYMENT_URL}"],
      kept: ["    retries: 1"],
      footer: [],
      add: ["    timeout: 10s", "    retry-on: [504]"],
      del: ["    timeout: 3s", "    retry-on: []"],
    };
  }
  if (file.endsWith(".kts")) {
    return {
      header: ["plugins {", '    kotlin("jvm") version "2.3.0"'],
      kept: ["}", "", "dependencies {", '    implementation(project(":core"))'],
      footer: ["}"],
      add: [
        '    id("org.springframework.boot") version "4.0.{n}"',
        '    implementation("org.springframework.boot:spring-boot-starter-web:4.0.{n}")',
      ],
      del: [
        '    id("org.springframework.boot") version "3.3.{n}"',
        '    implementation("org.springframework.boot:spring-boot-starter-web:3.3.{n}")',
      ],
    };
  }
  if (file.endsWith(".json")) {
    return {
      header: ["{", '  "name": "web",', '  "private": true,', '  "dependencies": {'],
      kept: ['    "react": "^19.2.0",', '    "react-dom": "^19.2.0",'],
      footer: ["  }", "}"],
      add: ['    "vite": "^7.{n}.0",'],
      del: ['    "vite": "^6.{n}.0",'],
    };
  }
  if (/\.(tsx?|html)$/.test(file)) {
    return {
      header: fill(['import { useState } from "react";', 'import { api } from "../api";', "", "export function {Stem}() {"]),
      kept: ["  const [page, setPage] = useState(1);", "", "  const items = api.useList(page);", ""],
      footer: ["}"],
      add: fill([
        "  const step{n} = api.use{Stem}(page);",
        "  if (step{n}.loading) {",
        "    return <Spinner label={`Loading {stem}`} />;",
        "  }",
        "  // {stem}: handles case {n}",
      ]),
      del: fill(["  // TODO {n}: remove the old {stem} view", "  const legacy{n} = api.legacy();"]),
    };
  }
  return {
    header: fill([
      "package shop.{dir}",
      "",
      "import shop.core.Repository",
      "import shop.core.Result",
      "",
      "class {Stem}(",
      "    private val repository: Repository,",
      ") {",
    ]),
    kept: [
      "    fun find(id: Long) = repository.find(id)",
      "",
      "    fun list(page: Int) = repository.page(page)",
      "",
      "    fun count() = repository.count()",
      "",
      "    fun exists(id: Long) = repository.exists(id)",
      "",
      "    fun delete(id: Long) = repository.delete(id)",
    ],
    footer: ["}"],
    add: fill([
      "    fun handle{n}(request: {Stem}Request): Result<{Stem}> {",
      "        val current = repository.find(request.id) ?: return Result.notFound()",
      '        check(current.version == request.version) { "{stem} changed since read" }',
      "        return Result.ok(repository.save(current.apply(request)))",
      "    }",
      "    // {stem}: handles case {n}",
    ]),
    del: fill(['    @Deprecated("use handle{n}")', "    fun legacy{n}() = repository.findAllLegacy()"]),
  };
}

// take returns n lines cycling through a template, numbering each cycle.
function take(template: string[], n: number): string[] {
  return Array.from({ length: n }, (_, i) => template[i % template.length].replaceAll("{n}", String(Math.floor(i / template.length) + 1)));
}

export function mockFileChange(path: string, insertions: number, deletions: number): FileChange {
  const t = templates(path);
  if (deletions === 0) {
    // A new file: every line is added, starting with the usual header.
    const lines = [...t.header, ...take(t.add, Math.max(0, insertions - t.header.length))].slice(0, insertions);
    return { path, status: "added", old: null, new: lines };
  }
  // A modified file: changes in two places, separated by kept lines.
  const half = (x: number) => Math.ceil(x / 2);
  const adds = take(t.add, insertions);
  const dels = take(t.del, deletions);
  const top = t.kept.slice(0, Math.ceil(t.kept.length / 2));
  const bottom = t.kept.slice(top.length);
  return {
    path,
    status: "modified",
    old: [...t.header, ...dels.slice(0, half(deletions)), ...top, ...bottom, ...dels.slice(half(deletions)), ...t.footer],
    new: [...t.header, ...adds.slice(0, half(insertions)), ...top, ...bottom, ...adds.slice(half(insertions)), ...t.footer],
  };
}
