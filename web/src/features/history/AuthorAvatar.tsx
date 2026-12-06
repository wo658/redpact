export function AuthorAvatar({ name }: { name: string }) {
  const initial = Array.from(name.trim())[0];
  if (!initial) {
    return null;
  }
  return (
    <span className="author-avatar" aria-hidden="true">
      {initial.toLocaleUpperCase()}
    </span>
  );
}
