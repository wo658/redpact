// refractor 3 ships without type definitions; this is the part the code views use.
declare module "refractor" {
  const refractor: {
    registered(language: string): boolean;
    highlight(value: string, language: string): unknown[];
  };
  export default refractor;
}
