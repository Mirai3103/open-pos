import { useEffect, useState, useSyncExternalStore } from "react";
import { playErrorBuzz } from "@/lib/sound";
import {
  createCategoryEditor,
  createGroupEditor,
  createItemEditor,
  type CategoryEditor,
  type CategoryEditorProps,
  type CategoryEditorState,
  type GroupEditor,
  type GroupEditorProps,
  type GroupEditorState,
  type ItemEditor,
  type ItemEditorProps,
  type ItemEditorState,
} from "../lib/catalog-editor";
import { useCatalogSave } from "./use-catalog-admin";

export function useItemEditor(props: ItemEditorProps): { editor: ItemEditor; state: ItemEditorState } {
  const { controller } = useCatalogSave();
  const [editor] = useState(() =>
    createItemEditor(props, { save: controller, errorSound: playErrorBuzz }),
  );
  useEffect(() => {
    editor.setProps(props);
  }, [editor, props]);
  const state = useSyncExternalStore(editor.subscribe, editor.getState, editor.getState);
  return { editor, state };
}

export function useCategoryEditor(props: CategoryEditorProps): { editor: CategoryEditor; state: CategoryEditorState } {
  const { controller } = useCatalogSave();
  const [editor] = useState(() =>
    createCategoryEditor(props, { save: controller, errorSound: playErrorBuzz }),
  );
  useEffect(() => {
    editor.setProps(props);
  }, [editor, props]);
  const state = useSyncExternalStore(editor.subscribe, editor.getState, editor.getState);
  return { editor, state };
}

export function useGroupEditor(props: GroupEditorProps): { editor: GroupEditor; state: GroupEditorState } {
  const { controller } = useCatalogSave();
  const [editor] = useState(() =>
    createGroupEditor(props, { save: controller, errorSound: playErrorBuzz }),
  );
  useEffect(() => {
    editor.setProps(props);
  }, [editor, props]);
  const state = useSyncExternalStore(editor.subscribe, editor.getState, editor.getState);
  return { editor, state };
}
