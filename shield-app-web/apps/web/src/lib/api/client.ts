import { createShieldClient } from "@shield/api-client";

import { API_BASE_URL } from "./base.ts";

export const api = createShieldClient(API_BASE_URL);
