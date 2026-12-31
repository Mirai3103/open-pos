import { Tabs } from "@base-ui/react/tabs";
import { Toast } from "@base-ui/react/toast";
import { CheckCircle2 } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { CartView } from "./components/cart-view";
import { GuestHeader, type GuestTab } from "./components/guest-header";
import { ItemCustomizerSheet } from "./components/item-customizer-sheet";
import { buildCartInputFromSelection } from "./components/menu-helpers";
import { MenuView } from "./components/menu-view";
import { StateScreen, type StateScreenKind } from "./components/state-screen";
import { TableOrdersView } from "./components/table-orders-view";
import {
  type GuestMenuItem,
  type GuestMenuResponse,
  type GuestOrderRequest,
  type GuestTableStatusResponse,
  fetchGuestMenu,
  fetchGuestStatus,
  isGuestApiError,
  requestGuestBill,
  submitGuestOrder,
} from "./lib/api";
import { BRAND_NAME } from "./lib/brand";
import {
  type AddCartItemInput,
  type CartItem,
  calculateCartTotals,
  createCartStorage,
  toSubmitGuestOrderItems,
} from "./lib/cart-store";
import {
  countTableOrderUnits,
  formatBillRequestError,
  formatSubmitOrderError,
  generateClientRequestId,
  initialLoadFailure,
  parseGuestTokenFromPath,
} from "./lib/guest-helpers";
import { MAX_UNITS_PER_ROUND } from "./lib/pricing";
import {
  GUEST_TOAST_TIMEOUT_MS,
  guestToastManager,
  showGuestToast,
} from "./lib/toast";

const STATUS_POLL_INTERVAL_MS = 6000;

function GuestToastViewport({ aboveCartBar }: { aboveCartBar: boolean }) {
  const { toasts } = Toast.useToastManager();

  return (
    <Toast.Portal>
      <Toast.Viewport
        aria-label="Thông báo"
        className={`fixed left-1/2 -translate-x-1/2 z-50 w-full max-w-md px-4 pointer-events-none flex flex-col items-center gap-2 transition-[bottom] duration-200 ease-surface-enter ${
          aboveCartBar
            ? "bottom-[calc(5.25rem+env(safe-area-inset-bottom))]"
            : "bottom-[max(1.5rem,env(safe-area-inset-bottom))]"
        }`}
      >
        {toasts.map((toast) => (
          <Toast.Root
            key={toast.id}
            toast={toast}
            swipeDirection={["down", "right"]}
            className="pointer-events-auto max-w-full px-4 py-2.5 rounded-full bg-espresso-dark text-on-espresso-dark shadow-sm transform-[translate3d(var(--toast-swipe-movement-x,0px),var(--toast-swipe-movement-y,0px),0)] transition-[transform,opacity] duration-200 ease-surface-enter data-swiping:duration-0 data-starting-style:opacity-0 data-starting-style:transform-[translate3d(0,12px,0)] data-ending-style:opacity-0 data-ending-style:transform-[translate3d(0,12px,0)] data-limited:opacity-0"
          >
            <Toast.Content className="flex items-center gap-2">
              <CheckCircle2 className="w-4 h-4 shrink-0" strokeWidth={1.5} aria-hidden="true" />
              <Toast.Title className="font-label text-label-md" />
            </Toast.Content>
          </Toast.Root>
        ))}
      </Toast.Viewport>
    </Toast.Portal>
  );
}

type AppScreenState = StateScreenKind | "ready";

interface CustomizerTarget {
  item: GuestMenuItem;
  editingCartItem: CartItem | null;
}

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException
    ? error.name === "AbortError"
    : error instanceof Error && error.name === "AbortError";
}

function mergePendingRequest(
  prev: GuestTableStatusResponse | null,
  submitted: GuestOrderRequest,
): GuestTableStatusResponse | null {
  if (!prev) {
    return prev;
  }
  if (submitted.state !== "PENDING") {
    return prev;
  }
  if (prev.pending_requests.some((req) => req.id === submitted.id)) {
    return prev;
  }
  const nextPending = [...prev.pending_requests, submitted];
  const pendingTotal = nextPending.reduce((sum, req) => sum + req.estimated_total_vnd, 0);
  return {
    ...prev,
    pending_requests: nextPending,
    totals: {
      ...prev.totals,
      pending_total_vnd: pendingTotal,
    },
  };
}

interface InitialSnapshotResult {
  screenState: AppScreenState;
  menu: GuestMenuResponse | null;
  status: GuestTableStatusResponse | null;
}

async function fetchInitialSnapshot(
  guestToken: string,
  signal?: AbortSignal,
): Promise<InitialSnapshotResult | null> {
  try {
    const [menuRes, statusRes] = await Promise.all([
      fetchGuestMenu(guestToken, signal),
      fetchGuestStatus(guestToken, signal),
    ]);
    if (signal?.aborted) {
      return null;
    }

    let nextState: AppScreenState = "ready";
    if (!menuRes.feature_enabled || !statusRes.feature_enabled) {
      nextState = "feature_disabled";
    } else if (menuRes.unavailable_reason === "TABLE_UNAVAILABLE") {
      nextState = "table_unavailable";
    }

    return {
      screenState: nextState,
      menu: menuRes,
      status: statusRes,
    };
  } catch (error) {
    if (signal?.aborted || isAbortError(error)) {
      return null;
    }
    return { screenState: initialLoadFailure(error), menu: null, status: null };
  }
}

export function App() {
  const token = useMemo(
    () => (typeof window !== "undefined" ? parseGuestTokenFromPath(window.location.pathname) : null),
    [],
  );

  const cartStorage = useMemo(() => (token ? createCartStorage(token) : null), [token]);

  const [screenState, setScreenState] = useState<AppScreenState>(() =>
    token ? "loading" : "invalid_token",
  );
  const [retrying, setRetrying] = useState(false);
  const [menu, setMenu] = useState<GuestMenuResponse | null>(null);
  const [status, setStatus] = useState<GuestTableStatusResponse | null>(null);
  const [activeTab, setActiveTab] = useState<GuestTab>("menu");
  const [cartOpen, setCartOpen] = useState(false);
  const [cartItems, setCartItems] = useState<CartItem[]>(() => cartStorage?.load() ?? []);
  const [customizer, setCustomizer] = useState<CustomizerTarget | null>(null);
  const [submittingOrder, setSubmittingOrder] = useState(false);
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [requestingBill, setRequestingBill] = useState(false);
  const [billError, setBillError] = useState<string | null>(null);
  const [qrRevealed, setQrRevealed] = useState(false);

  // Stable idempotency key per cart attempt; reset on cart mutation or successful submit.
  const clientRequestIdRef = useRef<string | null>(null);
  // Monotonic epoch & active AbortController prevent stale polls from overwriting newer mutations.
  const statusEpochRef = useRef(0);
  const activePollControllerRef = useRef<AbortController | null>(null);

  const showToast = useCallback((message: string) => {
    showGuestToast(message);
  }, []);

  const handleRetryInitialLoad = useCallback(async () => {
    if (!token) {
      setScreenState("invalid_token");
      return;
    }
    setRetrying(true);
    try {
      const result = await fetchInitialSnapshot(token);
      if (!result) {
        return;
      }
      if (result.menu) {
        setMenu(result.menu);
      }
      if (result.status) {
        statusEpochRef.current += 1;
        setStatus(result.status);
        setBillError(null);
      }
      setScreenState(result.screenState);
    } finally {
      setRetrying(false);
    }
  }, [token]);

  useEffect(() => {
    if (!token) {
      return;
    }
    const controller = new AbortController();
    void fetchInitialSnapshot(token, controller.signal).then((result) => {
      if (!result || controller.signal.aborted) {
        return;
      }
      if (result.menu) {
        setMenu(result.menu);
      }
      if (result.status) {
        statusEpochRef.current += 1;
        setStatus(result.status);
        setBillError(null);
      }
      setScreenState(result.screenState);
    });
    return () => {
      controller.abort();
    };
  }, [token]);

  useEffect(() => {
    if (!menu) {
      return;
    }
    const store = menu.store_name.trim() || BRAND_NAME;
    const table = menu.table_name.trim();
    document.title = table ? `${store} · ${table}` : store;
  }, [menu]);

  const refreshStatus = useCallback(
    async (options?: { force?: boolean }) => {
      if (!token) {
        return;
      }
      const force = options?.force ?? false;
      if (activePollControllerRef.current) {
        if (!force) {
          return;
        }
        activePollControllerRef.current.abort();
        activePollControllerRef.current = null;
      }

      const controller = new AbortController();
      activePollControllerRef.current = controller;
      const epoch = ++statusEpochRef.current;

      try {
        const freshStatus = await fetchGuestStatus(token, controller.signal);
        if (controller.signal.aborted || epoch !== statusEpochRef.current) {
          return;
        }
        setStatus(freshStatus);
        if (freshStatus.bill_request.open) {
          setBillError(null);
        }
        if (!freshStatus.feature_enabled) {
          setCartOpen(false);
          setScreenState("feature_disabled");
        }
      } catch (error) {
        if (
          controller.signal.aborted ||
          isAbortError(error) ||
          epoch !== statusEpochRef.current
        ) {
          return;
        }
        if (isGuestApiError(error)) {
          if (error.status === 404 || error.code === "GUEST_TABLE_NOT_FOUND") {
            setCartOpen(false);
            setScreenState("invalid_token");
          } else if (error.code === "GUEST_ORDER_DISABLED") {
            setCartOpen(false);
            setScreenState("feature_disabled");
          }
        }
      } finally {
        if (activePollControllerRef.current === controller) {
          activePollControllerRef.current = null;
        }
      }
    },
    [token],
  );

  const refreshMenuSilently = useCallback(async () => {
    if (!token) {
      return;
    }
    try {
      const freshMenu = await fetchGuestMenu(token);
      setMenu(freshMenu);
      if (!freshMenu.feature_enabled) {
        setCartOpen(false);
        setScreenState("feature_disabled");
      } else if (freshMenu.unavailable_reason === "TABLE_UNAVAILABLE") {
        setCartOpen(false);
        setScreenState("table_unavailable");
      }
    } catch {
      // Non-fatal background refresh.
    }
  }, [token]);

  // Poll table status every 6 seconds while active & visible, plus immediate refresh on resume.
  useEffect(() => {
    if (!token || screenState !== "ready") {
      return;
    }

    const intervalId = window.setInterval(() => {
      if (document.visibilityState === "visible") {
        void refreshStatus();
      }
    }, STATUS_POLL_INTERVAL_MS);

    function handleVisibilityChange() {
      if (document.visibilityState === "visible") {
        void refreshStatus();
      }
    }

    document.addEventListener("visibilitychange", handleVisibilityChange);
    return () => {
      window.clearInterval(intervalId);
      document.removeEventListener("visibilitychange", handleVisibilityChange);
      statusEpochRef.current += 1;
      activePollControllerRef.current?.abort();
      activePollControllerRef.current = null;
    };
  }, [token, screenState, refreshStatus]);

  const menuItemById = useMemo(() => {
    const map = new Map<string, GuestMenuItem>();
    if (!menu) {
      return map;
    }
    for (const category of menu.categories) {
      for (const item of category.items) {
        map.set(item.id, item);
      }
    }
    return map;
  }, [menu]);

  const applyCartUpdate = useCallback((nextItems: CartItem[]) => {
    setCartItems(nextItems);
    clientRequestIdRef.current = null;
    setSubmitError(null);
  }, []);

  const handleQuickAdd = useCallback(
    (item: GuestMenuItem) => {
      if (!cartStorage) {
        return;
      }
      const input = buildCartInputFromSelection(item, null, [], 1, "");
      applyCartUpdate(cartStorage.add(input));
      showToast(`Đã thêm ${item.name} vào giỏ`);
    },
    [cartStorage, applyCartUpdate, showToast],
  );

  const handleConfirmCustomizer = useCallback(
    (input: AddCartItemInput, editingCartKey?: string) => {
      if (!cartStorage) {
        return;
      }
      const next = editingCartKey
        ? cartStorage.replace(editingCartKey, input)
        : cartStorage.add(input);
      applyCartUpdate(next);
      setCustomizer(null);
      if (!editingCartKey) {
        showToast(`Đã thêm ${input.itemName} vào giỏ`);
      }
    },
    [cartStorage, applyCartUpdate, showToast],
  );

  const handleUpdateCartQuantity = useCallback(
    (key: string, quantity: number) => {
      if (!cartStorage) {
        return;
      }
      applyCartUpdate(cartStorage.updateQuantity(key, quantity));
    },
    [cartStorage, applyCartUpdate],
  );

  const handleEditCartItem = useCallback(
    (cartItem: CartItem) => {
      const liveItem = menuItemById.get(cartItem.menuItemId);
      if (!liveItem) {
        return;
      }
      setCustomizer({ item: liveItem, editingCartItem: cartItem });
    },
    [menuItemById],
  );

  const handleSubmitOrder = useCallback(async () => {
    if (!token || !cartStorage || submittingOrder || cartItems.length === 0) {
      return;
    }
    const { totalItems } = calculateCartTotals(cartItems);
    if (totalItems > MAX_UNITS_PER_ROUND) {
      return;
    }

    const requestId = clientRequestIdRef.current ?? generateClientRequestId();
    clientRequestIdRef.current = requestId;

    setSubmittingOrder(true);
    setSubmitError(null);

    try {
      const created = await submitGuestOrder(token, {
        client_request_id: requestId,
        items: toSubmitGuestOrderItems(cartItems),
      });

      applyCartUpdate(cartStorage.clear());
      statusEpochRef.current += 1;
      setStatus((prev) => mergePendingRequest(prev, created));
      setCartOpen(false);
      setActiveTab("orders");
      showToast("Đã gửi yêu cầu cho phục vụ");
      void refreshStatus({ force: true });
    } catch (error) {
      if (isGuestApiError(error)) {
        if (error.status === 404 || error.code === "GUEST_TABLE_NOT_FOUND") {
          setCartOpen(false);
          setScreenState("invalid_token");
          return;
        }
        if (error.code === "GUEST_ORDER_DISABLED") {
          setCartOpen(false);
          setScreenState("feature_disabled");
          return;
        }
        if (error.code === "TABLE_UNAVAILABLE") {
          setCartOpen(false);
          setScreenState("table_unavailable");
          return;
        }
        if (
          error.code === "ITEM_UNAVAILABLE" ||
          error.code === "INVALID_SELECTION" ||
          error.code === "SHIFT_NOT_OPEN" ||
          error.code === "SHIFT_CLOSED"
        ) {
          void refreshMenuSilently();
        }
      }
      // Preserve cart & clientRequestIdRef so retrying on flaky Wi-Fi is idempotent.
      setSubmitError(formatSubmitOrderError(error));
    } finally {
      setSubmittingOrder(false);
    }
  }, [
    token,
    cartStorage,
    submittingOrder,
    cartItems,
    applyCartUpdate,
    showToast,
    refreshStatus,
    refreshMenuSilently,
  ]);

  // Staff acknowledging the bill call must not take the QR away mid-transfer, so
  // it stays revealed until nothing is left to pay by QR.
  const hasVietQr = Boolean(status?.vietqr);
  if (!hasVietQr && qrRevealed) {
    setQrRevealed(false);
  } else if (hasVietQr && status?.bill_request.open && !qrRevealed) {
    setQrRevealed(true);
  }

  const handleRequestBill = useCallback(async () => {
    if (!token || requestingBill) {
      return;
    }
    setRequestingBill(true);
    setBillError(null);
    // Show the QR even if calling staff fails: the guest can still transfer.
    setQrRevealed(hasVietQr);

    try {
      const res = await requestGuestBill(token);
      statusEpochRef.current += 1;
      setStatus((prev) =>
        prev
          ? {
              ...prev,
              bill_request: {
                open: true,
                created_at: res.created_at,
              },
            }
          : prev,
      );
      void refreshStatus({ force: true });
    } catch (error) {
      if (isGuestApiError(error)) {
        if (error.status === 404 || error.code === "GUEST_TABLE_NOT_FOUND") {
          setScreenState("invalid_token");
          return;
        }
        if (error.code === "GUEST_ORDER_DISABLED") {
          setScreenState("feature_disabled");
          return;
        }
        if (error.code === "TABLE_UNAVAILABLE") {
          setScreenState("table_unavailable");
          return;
        }
      }
      setBillError(formatBillRequestError(error));
    } finally {
      setRequestingBill(false);
    }
  }, [token, requestingBill, hasVietQr, refreshStatus]);

  const handleTabChange = useCallback(
    (tab: GuestTab) => {
      setActiveTab(tab);
      if (tab === "orders") {
        void refreshStatus();
      }
    },
    [refreshStatus],
  );

  const { totalItems: cartItemCount, totalVnd: cartTotalVnd } = useMemo(
    () => calculateCartTotals(cartItems),
    [cartItems],
  );
  const ordersBadgeCount = useMemo(() => countTableOrderUnits(status), [status]);

  if (screenState !== "ready" || !menu || !status) {
    const stateKind: StateScreenKind = screenState === "ready" ? "loading" : screenState;
    return (
      <StateScreen
        kind={stateKind}
        storeName={menu?.store_name}
        tableName={menu?.table_name ?? status?.table_name}
        onRetry={
          stateKind === "network_error" || stateKind === "busy" || stateKind === "table_unavailable"
            ? () => void handleRetryInitialLoad()
            : undefined
        }
        retrying={retrying}
      />
    );
  }

  return (
    <Toast.Provider
      toastManager={guestToastManager}
      timeout={GUEST_TOAST_TIMEOUT_MS}
      limit={1}
    >
      {cartOpen ? (
        <CartView
          tableName={menu.table_name}
          items={cartItems}
          acceptingOrders={menu.accepting_orders}
          submitting={submittingOrder}
          submitError={submitError}
          canEditItem={(menuItemId) => menuItemById.has(menuItemId)}
          onBack={() => setCartOpen(false)}
          onEditItem={handleEditCartItem}
          onUpdateQuantity={handleUpdateCartQuantity}
          onSubmit={() => void handleSubmitOrder()}
        />
      ) : (
        <Tabs.Root
          value={activeTab}
          onValueChange={(nextValue) => {
            if (nextValue === "menu" || nextValue === "orders") {
              handleTabChange(nextValue);
            }
          }}
          className="min-h-dvh w-full max-w-md mx-auto bg-surface text-on-surface flex flex-col"
        >
          <GuestHeader
            storeName={menu.store_name}
            tableName={menu.table_name}
            ordersCount={ordersBadgeCount}
          />

          <Tabs.Panel value="menu" className="flex-1 flex flex-col outline-none">
            <MenuView
              menu={menu}
              cartItemCount={cartItemCount}
              cartTotalVnd={cartTotalVnd}
              onSelectItem={(item) => setCustomizer({ item, editingCartItem: null })}
              onQuickAdd={handleQuickAdd}
              onOpenCart={() => {
                setSubmitError(null);
                setCartOpen(true);
              }}
            />
          </Tabs.Panel>

          <Tabs.Panel value="orders" className="flex-1 flex flex-col outline-none">
            <TableOrdersView
              storeName={menu.store_name}
              tableName={menu.table_name}
              status={status}
              requestingBill={requestingBill}
              billError={billError}
              qrRevealed={qrRevealed}
              onRequestBill={() => void handleRequestBill()}
              onGoToMenu={() => setActiveTab("menu")}
            />
          </Tabs.Panel>
        </Tabs.Root>
      )}

      <ItemCustomizerSheet
        item={customizer?.item ?? null}
        initialCartItem={customizer?.editingCartItem ?? null}
        onClose={() => setCustomizer(null)}
        onConfirm={handleConfirmCustomizer}
      />

      <GuestToastViewport
        aboveCartBar={!cartOpen && activeTab === "menu" && cartItemCount >= 1}
      />
    </Toast.Provider>
  );
}

export default App;
