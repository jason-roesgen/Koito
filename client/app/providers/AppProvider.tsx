import { getCfg, type User } from "api/api";
import { createContext, useContext, useEffect, useState } from "react";
import { useAnalyticsScope } from "~/hooks/useAnalyticsScope";
import { useDashboardPreferences } from "~/hooks/useDashboardPreferences";
import { checkKoitoUpdate, type KoitoUpdate } from "~/utils/koitoUpdates";

interface AppContextType {
  dashboard: ReturnType<typeof useDashboardPreferences>;
  analytics: ReturnType<typeof useAnalyticsScope>;
  user: User | null | undefined;
  configurableHomeActivity: boolean;
  homeItems: number;
  defaultTheme: string;
  currentVersion: string;
  updateAvailable: boolean;
  update: KoitoUpdate | null;
  firstActivity: Date | undefined;
  setConfigurableHomeActivity: (value: boolean) => void;
  setHomeItems: (value: number) => void;
  setUsername: (value: string) => void;
}

const AppContext = createContext<AppContextType | undefined>(undefined);

export const useAppContext = () => {
  const context = useContext(AppContext);
  if (context === undefined) {
    throw new Error("useAppContext must be used within an AppProvider");
  }
  return context;
};

export const AppProvider = ({ children }: { children: React.ReactNode }) => {
  const dashboard = useDashboardPreferences();
  const [user, setUser] = useState<User | null | undefined>(undefined);
  const analytics = useAnalyticsScope(user);
  const [defaultTheme, setDefaultTheme] = useState<string | undefined>(
    undefined,
  );
  const [configurableHomeActivity, setConfigurableHomeActivity] =
    useState<boolean>(false);
  const [homeItems, setHomeItems] = useState<number>(0);

  const setUsername = (value: string) => {
    if (!user) {
      return;
    }
    setUser({ ...user, username: value });
  };

  const currentVersion = import.meta.env.VITE_KOITO_VERSION || "dev";

  const [update, setUpdate] = useState<KoitoUpdate | null>(null);
  const [firstActivity, setFirstActivity] = useState<Date | undefined>();

  useEffect(() => {
    fetch("/apis/web/v1/user")
      .then((res) => res.json())
      .then((data) => {
        data.error ? setUser(null) : setUser(data);
      })
      .catch(() => setUser(null));

    setConfigurableHomeActivity(true);
    setHomeItems(12);

    getCfg().then((cfg) => {
      console.log(cfg);
      if (cfg.default_theme !== "") {
        setDefaultTheme(cfg.default_theme);
      } else {
        setDefaultTheme("yuu");
      }
    });

    fetch("/apis/web/v1/first-activity")
      .then((r) => r.json())
      .then((data) => {
        if (!data.error) {
          setFirstActivity(new Date(data.time));
        }
      })
      .catch(() => {});
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    const timeout = window.setTimeout(() => controller.abort(), 5000);
    void checkKoitoUpdate(currentVersion, controller.signal).then((result) => {
      window.clearTimeout(timeout);
      if (!controller.signal.aborted) setUpdate(result);
    });
    return () => {
      window.clearTimeout(timeout);
      controller.abort();
    };
  }, [currentVersion]);

  // Block rendering the app until config is loaded
  if (user === undefined || defaultTheme === undefined) {
    return null;
  }

  const contextValue: AppContextType = {
    dashboard,
    analytics,
    user,
    configurableHomeActivity,
    homeItems,
    defaultTheme,
    currentVersion,
    updateAvailable: update !== null,
    update,
    firstActivity,
    setConfigurableHomeActivity,
    setHomeItems,
    setUsername,
  };

  return (
    <AppContext.Provider value={contextValue}>{children}</AppContext.Provider>
  );
};
