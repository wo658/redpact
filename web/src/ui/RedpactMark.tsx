// The Redpact creature in purple on a transparent background, the same shape
// as public/favicon.svg. The eyes are holes, so it reads on light and dark.
export const MARK_PATH =
  "M142 257C142 171 180 111 252 111C301 111 333 127 347 160C350 169 354 172 362 177C379 189 388 205 388 222C388 258 351 275 305 281C296 282 293 287 299 294C316 317 326 353 326 382V388C326 406 318 413 302 413H282C266 413 259 405 259 389V378C259 351 235 352 235 374V388C235 405 224 413 208 413H178C154 413 142 401 142 378Z" +
  "M256 181A12 12 0 0 1 268 193V209A12 12 0 0 1 244 209V193A12 12 0 0 1 256 181Z" +
  "M317 181A12 12 0 0 1 329 193V209A12 12 0 0 1 305 209V193A12 12 0 0 1 317 181Z";

export function RedpactMark({ size = 20, className }: { size?: number; className?: string }) {
  return (
    <svg className={className} width={size} height={size} viewBox="105 102 320 320" aria-hidden="true" focusable="false">
      <path fill="#7772D5" fillRule="evenodd" d={MARK_PATH} />
    </svg>
  );
}
