"use client";

import {
  createContext,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";

import { identityApi } from "../lib/auth/api";
import {
  clearTokens,
  getAccessToken,
} from "../lib/auth/token-storage";

type User = Awaited<ReturnType<typeof identityApi.getMe>>;

type Credentials = {
  email: string;
  password: string;
};

type AuthContextType = {
  user: User | null;
  isAuthenticated: boolean;
  isLoading: boolean;
  login: (credentials: Credentials) => Promise<User>;
  logout: () => Promise<void>;
  updateUser: (user: User) => void;
  logoutAll: () => Promise<void>;
};

const AuthContext = createContext<AuthContextType | undefined>(undefined);

let refreshPromise: Promise<void> | null = null;

async function refreshSessionOnce(): Promise<void> {
  if (!refreshPromise) {
    refreshPromise = (async () => {
      try {
        await identityApi.refresh();
      } finally {
        refreshPromise = null;
      }
    })();
  }
  await refreshPromise;
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [isLoading, setIsLoading] = useState(true);

  useEffect(() => {

    async function checkAuth() 
    {
      try {

        if (!getAccessToken()) 
        {
          await refreshSessionOnce();
        }

        const currentUser = await identityApi.getMe();      
        setUser(currentUser);
      } 
      catch {
        clearTokens();
          setUser(null);
      } 
      finally {
        setIsLoading(false);
      }
    }

    checkAuth();
  }, []);

  async function login(credentials: Credentials) {
    try {
      await identityApi.login(credentials);

      const currentUser = await identityApi.getMe();
      setUser(currentUser);
       if (currentUser.role === "admin") {
        window.location.href = "/admin";
      }
      return currentUser;
    } 
    catch (error) 
    {
      setUser(null);
      throw error;
    }
  }

  async function logout() 
  {
    try {
      await identityApi.logout();
    } 
    finally {
      setUser(null);
    }
  }

  async function logoutAll() {
  try {
    await identityApi.logoutAll();
  } finally {
    setUser(null);
  }
  }

  return (
    <AuthContext.Provider
      value={{
        user,
        isAuthenticated: user !== null,
        isLoading,
        login,
        logout,
        updateUser: setUser,
        logoutAll,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const context = useContext(AuthContext);

  if (!context) {
    throw new Error("useAuth must be used inside AuthProvider");
  }

  return context;
}
