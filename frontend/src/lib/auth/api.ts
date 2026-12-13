"use client";

import {
  createHttpClient,
  createIdentityApi,
  createHousingApi
} from "@platform/api-client";
import * as tokenStorage from "./token-storage";
import { redirectToLogin } from "./redirect";

export const http = createHttpClient({
  baseUrl: process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080/api/v1",

  getAccessToken: tokenStorage.getAccessToken,
  setTokens: tokenStorage.setTokens,
  clearTokens: tokenStorage.clearTokens,

  // Called after a refresh failure or a still-401 retry: the session is dead.
  onAuthFailure: () => {
    tokenStorage.clearTokens();
    redirectToLogin();
  },
});

export const identityApi = createIdentityApi(http);
export const housingApi = createHousingApi(http);
