import ConsignmentList from "@/components/ConsignmentList";

export default function Intake() {
  return (
    <ConsignmentList
      title="Intake & testing"
      intro="From accepted to priced: log arrival, fill the test sheet, propose a price, answer counter-offers, send PCs back."
      statuses={["accepted_for_intake", "received", "testing", "tested", "price_proposed", "countered", "return_requested", "returned"]}
    />
  );
}
