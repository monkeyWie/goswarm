export type Cycle = "month" | "year";
export type Choice = Cycle | "once_month" | "once_year";
type Copy = { zh: string; en: string };
export const cash = (c: number) =>
  "$" + (c / 100).toFixed(2).replace(/\.00$/, "");
type Offer = {
  upgradeQuote?: {
    token: string;
    timing: "immediate" | "next_period";
    expiresAt: number;
    first: number;
    credit: number;
    payable: number;
    introPeriods: number;
  };
  base: number;
  due: number;
  renewal: number;
  introPeriods: number;
  campaign?: string;
  banner?: { title: Copy; copy: Copy };
};
export type SubscriptionBenefit = Copy & { id: string } & (
    | { type: "text" | "boolean" }
    | {
        type: "quantity" | "choice";
        name: Copy;
        display: Copy;
        value: string | number;
      }
  );
export interface SubscriptionPlan {
  id: string;
  name: string;
  level: number;
  features: SubscriptionBenefit[];
  purchasable: boolean;
  termFeatures?: Partial<Record<Choice, SubscriptionBenefit[]>>;
  offers: Partial<Record<Choice, Offer>> | null;
  limits: {
    maxHostDevices: number | null;
    maxAgentsPerDevice: number | null;
    allowRelay: boolean;
  };
}
