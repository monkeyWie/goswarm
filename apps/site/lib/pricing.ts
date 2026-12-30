import type { SubscriptionPlan as Plan } from "../../../packages/account-ui/src/subscription-plan";
export interface HostedPricing {
  plans: Plan[];
  account: {
    plan: string;
    planLevel: number;
    periodEnd?: number;
    renewalAt?: number;
  } | null;
}

export type PricingData =
  { deployment: "self-hosted" } | ({ deployment: "saas" } & HostedPricing);

export interface PricingBinding {
  loadSitePricing: () => Promise<HostedPricing>;
}
