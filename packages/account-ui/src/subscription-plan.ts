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
export interface SubscriptionPlan {
  id: string;
  name: string;
  level: number;
  features: Copy[];
  purchasable: boolean;
  termFeatures?: Partial<Record<Choice, Copy[]>>;
  offers: Partial<Record<Choice, Offer>> | null;
  limits: {
    maxHostDevices: number | null;
    maxAgentsPerDevice: number | null;
    allowRelay: boolean;
  };
}
