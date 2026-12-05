/** Prettier (standalone build) with lazily imported plugins. */

export type Lang =
  | "js"
  | "ts"
  | "jsx"
  | "tsx"
  | "json"
  | "css"
  | "scss"
  | "less"
  | "html"
  | "vue"
  | "markdown"
  | "yaml"
  | "graphql";

export const LANGS: { id: Lang; name: string }[] = [
  { id: "js", name: "JavaScript" },
  { id: "ts", name: "TypeScript" },
  { id: "jsx", name: "JSX" },
  { id: "tsx", name: "TSX" },
  { id: "json", name: "JSON" },
  { id: "css", name: "CSS" },
  { id: "scss", name: "SCSS" },
  { id: "less", name: "Less" },
  { id: "html", name: "HTML" },
  { id: "vue", name: "Vue" },
  { id: "markdown", name: "Markdown" },
  { id: "yaml", name: "YAML" },
  { id: "graphql", name: "GraphQL" },
];

const PARSERS: Record<Lang, string> = {
  js: "babel",
  ts: "typescript",
  jsx: "babel",
  tsx: "typescript",
  json: "json",
  css: "css",
  scss: "scss",
  less: "less",
  html: "html",
  vue: "vue",
  markdown: "markdown",
  yaml: "yaml",
  graphql: "graphql",
};

export interface CodeOptions {
  printWidth: number;
  tabWidth: number;
  semi: boolean;
  singleQuote: boolean;
}

export const DEFAULT_OPTIONS: CodeOptions = { printWidth: 80, tabWidth: 2, semi: true, singleQuote: false };

export interface CodeError {
  message: string;
  line?: number;
  column?: number;
  /** Prettier's code frame, when it gives one */
  frame?: string;
}
export type CodeResult = { ok: true; output: string } | { ok: false; error: CodeError };

async function loadPlugins(lang: Lang): Promise<any[]> {
  const babel = () => import("prettier/plugins/babel");
  const estree = () => import("prettier/plugins/estree");
  const ts = () => import("prettier/plugins/typescript");
  const css = () => import("prettier/plugins/postcss");
  const html = () => import("prettier/plugins/html");
  const md = () => import("prettier/plugins/markdown");
  const yaml = () => import("prettier/plugins/yaml");
  const gql = () => import("prettier/plugins/graphql");
  switch (lang) {
    case "js":
    case "jsx":
    case "json":
      return Promise.all([babel(), estree()]);
    case "ts":
    case "tsx":
      return Promise.all([ts(), estree()]);
    case "css":
    case "scss":
    case "less":
      return Promise.all([css()]);
    case "html":
    case "vue":
      return Promise.all([html(), babel(), estree(), ts(), css()]);
    case "markdown":
      return Promise.all([md(), babel(), estree(), ts(), css(), html(), yaml()]);
    case "yaml":
      return Promise.all([yaml()]);
    case "graphql":
      return Promise.all([gql()]);
  }
}

export function describeError(e: any): CodeError {
  const raw = String(e?.message ?? e);
  const [head, ...rest] = raw.split("\n");
  const loc = e?.loc?.start ?? e?.loc;
  let line: number | undefined = typeof loc?.line === "number" ? loc.line : undefined;
  let column: number | undefined = typeof loc?.column === "number" ? loc.column : undefined;
  const m = /\((\d+):(\d+)\)\s*$/.exec(head);
  if (m) {
    line ??= +m[1];
    column ??= +m[2];
  }
  const message = head.replace(/\s*\(\d+:\d+\)\s*$/, "").replace(/^SyntaxError:\s*/, "");
  const frame = rest.join("\n").trim();
  return { message, line, column, frame: frame || undefined };
}

export async function formatCode(input: string, lang: Lang, o: CodeOptions = DEFAULT_OPTIONS): Promise<CodeResult> {
  if (!input.trim()) return { ok: true, output: "" };
  try {
    const [prettier, plugins] = await Promise.all([import("prettier/standalone"), loadPlugins(lang)]);
    const output = await prettier.format(input, {
      parser: PARSERS[lang],
      plugins,
      printWidth: o.printWidth,
      tabWidth: o.tabWidth,
      semi: o.semi,
      singleQuote: o.singleQuote,
    });
    return { ok: true, output };
  } catch (e) {
    return { ok: false, error: describeError(e) };
  }
}

export const SAMPLES: Record<Lang, string> = {
  js: "const add=(a,b)=>{return a+b}\nfunction greet(name){console.log(\"Hello, \"+name+\"!\")}\nexport default {add,greet}",
  ts: "interface User{id:number;name:string}\nconst users:User[]=[{id:1,name:'Ann'}]\nexport function find(id:number):User|undefined{return users.find(u=>u.id===id)}",
  jsx: "export function Hello({name}){return <div className=\"hello\" onClick={()=>alert(name)}><b>Hello</b>, {name}!</div>}",
  tsx: "export function Hello({name}:{name:string}){return <div className=\"hello\"><b>Hello</b>, {name}!</div>}",
  json: '{"name":"omnikit","tags":["a","b"],"nested":{"x":1,"y":[1,2,3]}}',
  css: "body{margin:0;padding:0}.card>.title{color:#333;font:14px/1.5 sans-serif}@media (max-width:600px){.card{display:none}}",
  scss: "$c:#333;.card{color:$c;&:hover{color:darken($c,10%)}.title{font-size:14px}}",
  less: "@c:#333;.card{color:@c;.title{font-size:14px}&:hover{color:lighten(@c,10%)}}",
  html: '<!doctype html><html><head><title>Hi</title></head><body><div class="a"><p>Hello <b>world</b></p><ul><li>1</li><li>2</li></ul></div></body></html>',
  vue: '<script setup lang="ts">\nimport {ref} from "vue"\nconst n=ref(0)\n</script>\n<template><button @click="n++">{{n}}</button></template>\n<style scoped>button{color:red}</style>',
  markdown: "# Title\n\n* item one\n* item two\n\n|a|b|\n|-|-|\n|1|2|\n\n```js\nconst a=1\n```",
  yaml: "name:   omnikit\nlist:\n    - a\n    -   b\nnested: {x: 1,   y: [1,2]}",
  graphql: "query Q($id:ID!){user(id:$id){id name friends(first:10){edges{node{id}}}}}",
};
