"use client";

import { useRouter } from "next/navigation";
import { createContext, useCallback, useContext, useEffect, useState } from "react";
import { api, type Me } from "./api";
import { DEFAULT_STORE_NAME } from "./brand";

type MeState = Me & { store_name: string; loading: boolean; refresh: () => Promise<void> };

const MeContext = createContext<MeState>({
  user: null,
  store_name: DEFAULT_STORE_NAME,
  loading: true,
  refresh: async () => {},
});

export function MeProvider({ children }: { children: React.ReactNode }) {
  const [me, setMe] = useState<Me>({ user: null });
  const [loading, setLoading] = useState(true);
  const refresh = useCallback(async () => {
    try {
      setMe(await api.get<Me>("/api/me"));
    } catch {
      setMe({ user: null });
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- loading the session once on mount
    refresh();
  }, [refresh]);
  const store_name = me.store_name || DEFAULT_STORE_NAME;
  useEffect(() => {
    document.title = store_name;
  }, [store_name]);
  return <MeContext.Provider value={{ ...me, store_name, loading, refresh }}>{children}</MeContext.Provider>;
}

export const useMe = () => useContext(MeContext);

// Shared by the nav and the account page. A failed POST still refreshes the session state and goes home.
export function useLogout() {
  const { refresh } = useMe();
  const router = useRouter();
  return useCallback(async () => {
    try {
      await api.post("/api/auth/logout");
    } catch {
      // fall through: refresh will show the real state
    }
    await refresh();
    router.push("/");
  }, [refresh, router]);
}
