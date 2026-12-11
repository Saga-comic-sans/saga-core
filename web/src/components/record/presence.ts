import { Extension } from "@tiptap/react";
import { Plugin, PluginKey } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";
import type { Node as PMNode } from "@tiptap/pm/model";

export const presenceKey = new PluginKey<DecorationSet>("presence");

/** Find the text range of `needle` in the document (first match). */
function findText(doc: PMNode, needle: string): { from: number; to: number } | null {
  let hit: { from: number; to: number } | null = null;
  doc.descendants((node, pos) => {
    if (hit || !node.isText || !node.text) return !hit;
    const i = node.text.indexOf(needle);
    if (i >= 0) hit = { from: pos + i, to: pos + i + needle.length };
    return false;
  });
  return hit;
}

/**
 * A colleague editing the same record on this node: their selection and caret,
 * drawn as decorations (Figma: Patient record › live line). In production the
 * positions come from the node's collaboration channel; here they are mocked.
 */
export const RemotePresence = Extension.create<{ name: string; anchor: string }>({
  name: "remotePresence",
  addOptions() {
    return { name: "Dr. N. Saidi", anchor: "titrate" };
  },
  addProseMirrorPlugins() {
    const { name, anchor } = this.options;
    const build = (doc: PMNode) => {
      const r = findText(doc, anchor);
      if (!r) return DecorationSet.empty;
      // Select from the anchor word to the end of its paragraph, caret at the end.
      const $from = doc.resolve(r.from);
      const end = $from.end();
      const caret = document.createElement("span");
      caret.className = "remote-caret";
      caret.setAttribute("data-name", name);
      caret.setAttribute("aria-label", `${name} is editing here`);
      return DecorationSet.create(doc, [Decoration.inline(r.from, end, { class: "remote-selection" }), Decoration.widget(end, caret, { side: 1 })]);
    };
    return [
      new Plugin({
        key: presenceKey,
        state: {
          init: (_, { doc }) => build(doc),
          apply: (tr, old) => (tr.docChanged ? build(tr.doc) : old),
        },
        props: { decorations: (state) => presenceKey.getState(state) },
      }),
    ];
  },
});
