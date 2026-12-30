import { describe, expect, it } from "bun:test";
import { ApiError } from "@/lib/unwrap";
import type { CatCategory, CatGroup, CatItem, CatRetiredGroup, CatalogModel } from "./catalog-model";
import {
  createCatalogSave,
  createCategoryEditor,
  createGroupEditor,
  createItemEditor,
  type CategoryEditorProps,
  type CatalogSave,
  type GroupEditorProps,
  type ItemEditorProps,
} from "./catalog-editor";
import type { ExecResult, Executor } from "./run-plan";
import type { Command, Step } from "./save-plan";

const retire = { reason: "NO_LONGER_OFFERED" as const, note: "" };
const blob = new Blob(["x"], { type: "image/webp" });

const retiredGroup: CatRetiredGroup = { id: "g-old", name: "Topping cũ", min: 1, max: 1 };

const category: CatCategory = {
  id: "c-tea",
  name: "Trà",
  icon: null,
  displayOrder: 1,
  groupIds: ["g-ice"],
  retiredGroupIds: [],
  preparationStationId: null,
  stationName: null,
  skipKitchenTicket: false,
  printLabel: true,
};

const item: CatItem = {
  id: "i-tea",
  categoryId: "c-tea",
  name: "Trà đào",
  code: null,
  badge: null,
  description: null,
  imageUrl: null,
  priceVnd: 45000,
  available: true,
  unorderable: null,
  sizes: [],
  directGroupIds: [],
  excludedGroupIds: [],
  retiredDirectGroupIds: [],
  retiredExcludedGroupIds: [],
};

const itemWithRetired: CatItem = { ...item, retiredDirectGroupIds: ["g-old"] };
const categoryWithRetired: CatCategory = { ...category, retiredGroupIds: ["g-old"] };

const group: CatGroup = {
  id: "g-ice",
  name: "Mức đá",
  min: 1,
  max: 1,
  options: [
    { id: "o-normal", name: "Bình thường", surchargeVnd: 0, available: true },
    { id: "o-none", name: "Không đá", surchargeVnd: 0, available: false },
  ],
  defaultOptionIds: ["o-normal"],
};

const model: CatalogModel = {
  categories: [categoryWithRetired],
  items: [item],
  groups: [group],
  retiredGroups: [retiredGroup],
};

type Handler = (cmd: Command, pin: string | null) => ExecResult | Promise<ExecResult>;

function fakeExec(handlers: Partial<Record<Command["type"], Handler>> = {}) {
  const calls: { cmd: Command; pin: string | null }[] = [];
  const exec: Executor = async (cmd, pin) => {
    calls.push({ cmd, pin });
    const handler = handlers[cmd.type];
    return handler ? await handler(cmd, pin) : undefined;
  };
  return { calls, exec };
}

function itemEditor(
  exec: Executor,
  overrides: Partial<ItemEditorProps> = {},
  requestPin: () => Promise<string | null> = async () => "1234",
) {
  const events = { closed: 0, created: [] as string[], saved: [] as string[], errors: 0 };
  let props: ItemEditorProps = {
    snapshot: itemWithRetired,
    model,
    defaultCategoryId: "c-tea",
    onClose: () => {
      events.closed += 1;
    },
    onCreated: (id) => {
      events.created.push(id);
    },
    onSaved: (message) => {
      events.saved.push(message);
    },
    ...overrides,
  };
  const save = createCatalogSave({ exec, requestPin });
  const editor = createItemEditor(props, { save, errorSound: () => (events.errors += 1) });
  return {
    editor,
    events,
    setProps: (next: Partial<ItemEditorProps>) => {
      props = { ...props, ...next };
      editor.setProps(props);
    },
  };
};

function categoryEditor(exec: Executor, overrides: Partial<CategoryEditorProps> = {}) {
  const events = { closed: 0, created: [] as string[], saved: [] as string[], errors: 0 };
  let props: CategoryEditorProps = {
    snapshot: categoryWithRetired,
    model,
    preparationStationsEnabled: true,
    onClose: () => {
      events.closed += 1;
    },
    onCreated: (id) => {
      events.created.push(id);
    },
    onSaved: (message) => {
      events.saved.push(message);
    },
    ...overrides,
  };
  const save = createCatalogSave({ exec, requestPin: async () => "1234" });
  const editor = createCategoryEditor(props, { save, errorSound: () => (events.errors += 1) });
  return {
    editor,
    events,
    setProps: (next: Partial<CategoryEditorProps>) => {
      props = { ...props, ...next };
      editor.setProps(props);
    },
  };
};

function groupEditor(exec: Executor, overrides: Partial<GroupEditorProps> = {}) {
  const events = { closed: 0, saved: [] as string[], errors: 0 };
  let props: GroupEditorProps = {
    snapshot: group,
    onClose: () => {
      events.closed += 1;
    },
    onSaved: (message) => {
      events.saved.push(message);
    },
    ...overrides,
  };
  const save = createCatalogSave({ exec, requestPin: async () => "1234" });
  const editor = createGroupEditor(props, { save, errorSound: () => (events.errors += 1) });
  return {
    editor,
    events,
    setProps: (next: Partial<GroupEditorProps>) => {
      props = { ...props, ...next };
      editor.setProps(props);
    },
  };
};

function cancelledSave(exec: Executor): { save: CatalogSave; attempts: Step[][] } {
  const base = createCatalogSave({ exec, requestPin: async () => "1234" });
  const attempts: Step[][] = [];
  return {
    attempts,
    save: {
      ...base,
      save: async (steps) => {
        attempts.push([...steps]);
        return { ok: false, cancelled: true, results: [], created: { optionIds: {} } };
      },
    },
  };
}

describe("createCatalogSave", () => {
  it("runs the plan, sets results, plays feedback, and refetches", async () => {
    const events: string[] = [];
    const { calls, exec } = fakeExec();
    const save = createCatalogSave({
      exec,
      requestPin: async () => "1234",
      refetch: async () => {
        events.push("refetch");
      },
      feedback: {
        success: () => events.push("success"),
        error: () => events.push("error"),
      },
    });
    const steps: Step[] = [{ label: "Tạo danh mục", cmd: { type: "category.create", name: "Bánh" } }];
    const outcome = await save.save(steps);
    expect(outcome.ok).toBe(true);
    expect(outcome.cancelled).toBe(false);
    expect(calls.map((c) => c.cmd.type)).toEqual(["category.create"]);
    expect(events).toEqual(["success", "refetch"]);
    expect(save.getState()).toEqual({
      saving: false,
      results: [{ label: "Tạo danh mục", type: "category.create", status: "done" }],
    });
  });

  it("asks for the PIN once when a step needs it and passes it to every step", async () => {
    let pinPrompts = 0;
    const { calls, exec } = fakeExec({
      "item.create": (cmd) => (cmd.type === "item.create" ? { created: "item", id: "i-1" } : undefined),
    });
    const save = createCatalogSave({
      exec,
      requestPin: async () => {
        pinPrompts += 1;
        return "9999";
      },
    });
    const steps: Step[] = [
      { label: "Tạo món", cmd: { type: "item.create", categoryId: "c-tea", name: "Trà", priceVnd: 1000 } },
      { label: "Cập nhật nhóm topping", cmd: { type: "item.groups", itemId: "$new", directGroupIds: [], excludedGroupIds: [] } },
    ];
    const outcome = await save.save(steps);
    expect(outcome.ok).toBe(true);
    expect(pinPrompts).toBe(1);
    expect(calls.map((c) => c.pin)).toEqual(["9999", "9999"]);
  });

  it("returns cancelled without running steps or refetching when the PIN prompt is cancelled", async () => {
    let refetches = 0;
    const { calls, exec } = fakeExec();
    const save = createCatalogSave({
      exec,
      requestPin: async () => null,
      refetch: () => {
        refetches += 1;
      },
    });
    const outcome = await save.save([
      { label: "Đổi giá món", cmd: { type: "item.reprice", itemId: "i-tea", priceVnd: 47000 } },
    ]);
    expect(outcome).toMatchObject({ ok: false, cancelled: true });
    expect(calls).toEqual([]);
    expect(refetches).toBe(0);
    expect(save.getState()).toEqual({ saving: false, results: null });
  });

  it("records a failed step and still refetches", async () => {
    let refetches = 0;
    const { exec } = fakeExec({
      "category.create": () => {
        throw new ApiError(409, "CONFLICT", "boom");
      },
    });
    const save = createCatalogSave({
      exec,
      requestPin: async () => "1234",
      refetch: () => {
        refetches += 1;
      },
    });
    const outcome = await save.save([{ label: "Tạo danh mục", cmd: { type: "category.create", name: "Bánh" } }]);
    expect(outcome.ok).toBe(false);
    expect(outcome.cancelled).toBe(false);
    expect(save.getState().results?.[0]).toMatchObject({ status: "failed", error: "Thao tác xung đột với trạng thái hiện tại." });
    expect(refetches).toBe(1);
  });
});

describe("ItemEditor", () => {
  it("removes the retired group from the form only after a successful detach", async () => {
    const { calls, exec } = fakeExec();
    const { editor, events } = itemEditor(exec);
    // The editor opened while g-old was still active, so the form still lists it.
    editor.setForm((f) => ({ ...f, directGroupIds: [...f.directGroupIds, "g-old"] }));
    await editor.detachRetiredGroup("g-old", "Topping cũ", "item");
    expect(calls.map((c) => c.cmd)).toEqual([
      { type: "item.groups", itemId: "i-tea", directGroupIds: [], excludedGroupIds: [] },
    ]);
    expect(editor.getState().form.directGroupIds).toEqual([]);
    expect(events.saved).toEqual(["Đã gỡ nhóm “Topping cũ” khỏi món"]);
  });

  it("keeps the retired group in the form when the detach save fails", async () => {
    const { exec } = fakeExec({
      "item.groups": () => {
        throw new ApiError(409, "CONFLICT", "boom");
      },
    });
    const { editor, events } = itemEditor(exec);
    editor.setForm((f) => ({ ...f, directGroupIds: [...f.directGroupIds, "g-old"] }));
    await editor.detachRetiredGroup("g-old", "Topping cũ", "item");
    expect(editor.getState().form.directGroupIds).toEqual(["g-old"]);
    expect(events.saved).toEqual([]);
    expect(editor.getState().results?.map((r) => r.status)).toEqual(["failed"]);
  });

  it("keeps the retired group in the form when the detach save is cancelled", async () => {
    const { calls, exec } = fakeExec();
    const { save, attempts } = cancelledSave(exec);
    const saved: string[] = [];
    const editor = createItemEditor(
      {
        snapshot: itemWithRetired,
        model,
        defaultCategoryId: "c-tea",
        onClose: () => {},
        onCreated: () => {},
        onSaved: (message) => saved.push(message),
      },
      { save },
    );
    editor.setForm((f) => ({ ...f, directGroupIds: [...f.directGroupIds, "g-old"] }));
    await editor.detachRetiredGroup("g-old", "Topping cũ", "item");
    expect(attempts.map((steps) => steps.map((s) => s.cmd.type))).toEqual([["item.groups"]]);
    expect(calls).toEqual([]);
    expect(editor.getState().form.directGroupIds).toEqual(["g-old"]);
    expect(saved).toEqual([]);
  });

  it("leaves the form and executor untouched when the Manager cancels the PIN prompt", async () => {
    const { calls, exec } = fakeExec();
    const { editor, events } = itemEditor(exec, {}, async () => null);
    editor.setForm((f) => ({ ...f, priceVnd: 47000 }));
    await editor.save();
    expect(calls).toEqual([]);
    expect(editor.getState().form.priceVnd).toBe(47000);
    expect(editor.getState().saving).toBe(false);
    expect(events.closed).toBe(0);
    expect(events.saved).toEqual([]);
  });

  it("sets field errors and plays the error sound without calling the executor on invalid input", async () => {
    const { calls, exec } = fakeExec();
    const { editor, events } = itemEditor(exec, { snapshot: null });
    await editor.save();
    expect(editor.getState().errors.name).toBe("Vui lòng nhập tên món");
    expect(events.errors).toBe(1);
    expect(calls).toEqual([]);
  });

  it("resumes a partial item create in edit mode against the created id", async () => {
    let detailAttempts = 0;
    const { calls, exec } = fakeExec({
      "item.create": () => ({ created: "item", id: "i-new" }),
      "item.details": () => {
        detailAttempts += 1;
        if (detailAttempts === 1) throw new ApiError(400, "BAD_REQUEST", "bad");
      },
    });
    const { editor, events, setProps } = itemEditor(exec, { snapshot: null });
    editor.setForm((f) => ({ ...f, name: "Trà mới", priceVnd: 45000, code: "tm", directGroupIds: ["g-ice"] }));
    await editor.save();
    expect(events.created).toEqual(["i-new"]);
    expect(events.closed).toBe(0);
    expect(events.saved).toEqual([]);
    expect(calls.map((c) => c.cmd.type)).toEqual(["item.create", "item.details"]);
    expect(editor.getState().results?.map((r) => r.status)).toEqual(["done", "failed", "pending"]);

    setProps({ snapshot: { ...item, id: "i-new", name: "Trà mới", priceVnd: 45000, code: null, directGroupIds: [] } });
    const beforeRetry = calls.length;
    await editor.save();
    const retryCommands = calls.slice(beforeRetry).map((c) => c.cmd);
    expect(retryCommands.some((cmd) => cmd.type === "item.create")).toBe(false);
    expect(retryCommands).toEqual([
      { type: "item.details", itemId: "i-new", code: "tm", badge: null, description: null },
      { type: "item.groups", itemId: "i-new", directGroupIds: ["g-ice"], excludedGroupIds: [] },
    ]);
    expect(events.saved).toEqual(["Đã lưu món Trà mới"]);
    expect(events.closed).toBe(1);
  });

  it("clears a finished image upload from the form after a partial failure so a retry does not re-upload", async () => {
    let failGroups = true;
    const { calls, exec } = fakeExec({
      "item.create": () => ({ created: "item", id: "i-new" }),
      "item.groups": () => {
        if (failGroups) throw new ApiError(409, "CONFLICT", "boom");
      },
    });
    const { editor, events, setProps } = itemEditor(exec, { snapshot: null });
    editor.setForm((f) => ({
      ...f,
      name: "Trà mới",
      priceVnd: 45000,
      image: { kind: "upload", blob, previewUrl: "blob:x" },
      directGroupIds: ["g-ice"],
    }));
    await editor.save();
    expect(calls.map((c) => c.cmd.type)).toEqual(["item.create", "item.image.set", "item.groups"]);
    expect(events.created).toEqual(["i-new"]);
    expect(editor.getState().form.image).toEqual({ kind: "keep" });
    expect(editor.getState().results?.map((r) => r.status)).toEqual(["done", "done", "failed"]);

    failGroups = false;
    setProps({
      snapshot: {
        ...item,
        id: "i-new",
        name: "Trà mới",
        priceVnd: 45000,
        imageUrl: "/media/new.webp",
        directGroupIds: [],
      },
    });
    const beforeRetry = calls.length;
    await editor.save();
    const retryTypes = calls.slice(beforeRetry).map((c) => c.cmd.type);
    expect(retryTypes).toEqual(["item.groups"]);
    expect(events.saved).toEqual(["Đã lưu món Trà mới"]);
    expect(events.closed).toBe(1);
  });

  it("queues a saved size retirement locally and retires the item through the executor", async () => {
    const sized: CatItem = {
      ...item,
      priceVnd: null,
      directGroupIds: [],
      sizes: [{ id: "s-m", name: "M", priceVnd: 39000, available: true }],
    };
    const { calls, exec } = fakeExec();
    const { editor, events } = itemEditor(exec, { snapshot: sized });
    editor.removeSize("s-m");
    expect(editor.getState().retiring).toEqual({ kind: "size", key: "s-m", name: "M" });
    expect(editor.getState().form.sizes).toHaveLength(1);
    expect(
      await editor.confirmRetire({ reason: "MENU_RESTRUCTURE", note: "bỏ size" }),
    ).toBeNull();
    expect(editor.getState().form.sizes).toEqual([]);
    expect(editor.getState().form.retiredSizes).toEqual([
      { id: "s-m", name: "M", retirement: { reason: "MENU_RESTRUCTURE", note: "bỏ size" } },
    ]);
    expect(editor.getState().retiring).toBeNull();
    expect(calls).toEqual([]);

    editor.setRetiring({ kind: "item" });
    expect(await editor.confirmRetire(retire)).toBeNull();
    expect(calls.map((c) => c.cmd)).toEqual([{ type: "item.retire", itemId: "i-tea", retirement: retire }]);
    expect(events.saved).toEqual(["Đã ngừng bán Trà đào"]);
    expect(events.closed).toBe(1);
  });

  it("returns the retire failure message and keeps the dialog open", async () => {
    const { exec } = fakeExec({
      "item.retire": () => {
        throw new ApiError(400, "BAD_REQUEST", "nope");
      },
    });
    const { editor, events } = itemEditor(exec);
    editor.setRetiring({ kind: "item" });
    const failure = await editor.confirmRetire(retire);
    expect(failure).toBe("Dữ liệu gửi lên không hợp lệ.");
    expect(editor.getState().retiring).toEqual({ kind: "item" });
    expect(events.saved).toEqual([]);
    expect(events.closed).toBe(0);
  });
});

describe("CategoryEditor", () => {
  it("removes the retired group from the form only after a successful detach", async () => {
    const { calls, exec } = fakeExec();
    const { editor, events } = categoryEditor(exec);
    editor.setForm((f) => ({ ...f, groupIds: [...f.groupIds, "g-old"] }));
    await editor.detachRetiredGroup("g-old", "Topping cũ");
    expect(calls.map((c) => c.cmd)).toEqual([
      { type: "category.groups", categoryId: "c-tea", groupIds: ["g-ice"] },
    ]);
    expect(editor.getState().form.groupIds).toEqual(["g-ice"]);
    expect(events.saved).toEqual(["Đã gỡ nhóm “Topping cũ” khỏi danh mục “Trà”"]);
  });

  it("keeps the retired group in the form when the detach save fails or is cancelled", async () => {
    const failing = fakeExec({
      "category.groups": () => {
        throw new ApiError(409, "CONFLICT", "boom");
      },
    });
    const failed = categoryEditor(failing.exec);
    failed.editor.setForm((f) => ({ ...f, groupIds: [...f.groupIds, "g-old"] }));
    await failed.editor.detachRetiredGroup("g-old", "Topping cũ");
    expect(failed.editor.getState().form.groupIds).toEqual(["g-ice", "g-old"]);
    expect(failed.events.saved).toEqual([]);

    const cancelledExec = fakeExec();
    const { save } = cancelledSave(cancelledExec.exec);
    const saved: string[] = [];
    const editor = createCategoryEditor(
      {
        snapshot: categoryWithRetired,
        model,
        preparationStationsEnabled: true,
        onClose: () => {},
        onCreated: () => {},
        onSaved: (message) => saved.push(message),
      },
      { save },
    );
    editor.setForm((f) => ({ ...f, groupIds: [...f.groupIds, "g-old"] }));
    await editor.detachRetiredGroup("g-old", "Topping cũ");
    expect(editor.getState().form.groupIds).toEqual(["g-ice", "g-old"]);
    expect(saved).toEqual([]);
  });

  it("resumes a partial category create in edit mode against the created id", async () => {
    let detailAttempts = 0;
    const { calls, exec } = fakeExec({
      "category.create": () => ({ created: "category", id: "c-new" }),
      "category.details": () => {
        detailAttempts += 1;
        if (detailAttempts === 1) throw new ApiError(400, "BAD_REQUEST", "bad");
      },
    });
    const { editor, events, setProps } = categoryEditor(exec, { snapshot: null });
    editor.setForm((f) => ({ ...f, name: "Bánh", icon: "cake", displayOrder: 2, groupIds: ["g-ice"] }));
    await editor.save();
    expect(events.created).toEqual(["c-new"]);
    expect(events.closed).toBe(0);
    expect(calls.map((c) => c.cmd.type)).toEqual(["category.create", "category.details"]);

    setProps({ snapshot: { ...category, id: "c-new", name: "Bánh", displayOrder: 0, groupIds: [] } });
    const beforeRetry = calls.length;
    await editor.save();
    const retryCommands = calls.slice(beforeRetry).map((c) => c.cmd);
    expect(retryCommands.some((cmd) => cmd.type === "category.create")).toBe(false);
    expect(retryCommands).toEqual([
      { type: "category.details", categoryId: "c-new", icon: "cake", displayOrder: 2 },
      { type: "category.groups", categoryId: "c-new", groupIds: ["g-ice"] },
    ]);
    expect(events.saved).toEqual(["Đã lưu danh mục Bánh"]);
    expect(events.closed).toBe(1);
  });

  it("retires the category through the executor", async () => {
    const { calls, exec } = fakeExec();
    const { editor, events } = categoryEditor(exec);
    editor.setRetiring({ kind: "category" });
    expect(await editor.confirmRetire(retire)).toBeNull();
    expect(calls.map((c) => c.cmd)).toEqual([{ type: "category.retire", categoryId: "c-tea", retirement: retire }]);
    expect(events.saved).toEqual(["Đã ngừng bán Trà"]);
    expect(events.closed).toBe(1);
    expect(editor.getState().retiring).toBeNull();
  });
});

describe("GroupEditor", () => {
  it("saves and closes on success", async () => {
    const { calls, exec } = fakeExec();
    const { editor, events } = groupEditor(exec);
    editor.setForm((f) => ({ ...f, name: "Mức đá mới" }));
    await editor.save();
    expect(calls.map((c) => c.cmd)).toEqual([{ type: "group.rename", groupId: "g-ice", name: "Mức đá mới" }]);
    expect(events.saved).toEqual(["Đã lưu nhóm Mức đá mới"]);
    expect(events.closed).toBe(1);
  });

  it("queues a saved option retirement locally and retires the group through the executor", async () => {
    const { calls, exec } = fakeExec();
    const { editor, events } = groupEditor(exec);
    editor.removeRow("o-normal");
    expect(editor.getState().retiring).toEqual({ kind: "option", key: "o-normal", name: "Bình thường" });
    expect(await editor.confirmRetire(retire)).toBeNull();
    expect(editor.getState().form.rows.map((r) => r.id)).toEqual(["o-none"]);
    expect(editor.getState().form.retiredOptions).toEqual([{ id: "o-normal", name: "Bình thường", retirement: retire }]);
    expect(calls).toEqual([]);

    editor.setRetiring({ kind: "group" });
    expect(await editor.confirmRetire(retire)).toBeNull();
    expect(calls.map((c) => c.cmd)).toEqual([{ type: "group.retire", groupId: "g-ice", retirement: retire }]);
    expect(events.saved).toEqual(["Đã ngừng bán Mức đá"]);
    expect(events.closed).toBe(1);
  });

  it("keeps the retire dialog open and returns the error when group retirement fails", async () => {
    const { exec } = fakeExec({
      "group.retire": () => {
        throw new ApiError(409, "CONFLICT", "nope");
      },
    });
    const { editor, events } = groupEditor(exec);
    editor.setRetiring({ kind: "group" });
    const failure = await editor.confirmRetire(retire);
    expect(failure).toBe("Thao tác xung đột với trạng thái hiện tại.");
    expect(editor.getState().retiring).toEqual({ kind: "group" });
    expect(events.saved).toEqual([]);
    expect(events.closed).toBe(0);
  });
});
