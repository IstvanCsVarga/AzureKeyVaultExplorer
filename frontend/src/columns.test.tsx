import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import { Kind, Reason } from "./api";
import { contents, days, go, item, trouble } from "./test/go";
import { open } from "./test/setup";

const heads = () => screen.getAllByRole("columnheader").slice(0, -1).map((h) => h.textContent);
const names = () => screen.getAllByRole("row").slice(1).map((r) => within(r).getAllByRole("gridcell")[0].textContent!.trim());
const box = () => within(screen.getByRole("dialog", { name: "Columns" }));
const listed = () => box().getAllByRole("checkbox").map((c) => `${(c as HTMLInputElement).checked ? "+" : "-"}${c.closest("label")!.textContent}`);
const choose = async (user: Awaited<ReturnType<typeof open>>) => user.click(await screen.findByRole("button", { name: "Choose columns" }));

/** keeps has the settings remember the columns, as Go does. */
function keeps(columns: string[]) {
  const settings = go.Settings.getMockImplementation()!;
  go.Settings.mockImplementation(async () => ({ ...(await settings()), columns }));
  go.SetColumns.mockImplementation(async (chosen) => void (columns = chosen!));
  return () => columns;
}

test("the user chooses the columns and their order", async () => {
  const kept = keeps(["expires", "updated"]);
  contents["payments-prod"] = [item(Kind.Secret, "a", { created: days(-400), contentType: "text/plain", tags: { owner: "ada", rotation: "quarterly" } })];
  const user = await open("payments-prod");
  await choose(user);
  expect(listed()).toEqual(["+Expires", "+Updated", "-Created", "-Content type", "-Tags"]);
  await user.click(box().getByRole("checkbox", { name: "Tags" }));
  await waitFor(() => expect(heads()).toEqual(["Name", "Expires", "Updated", "Tags"]));
  await user.click(box().getByRole("checkbox", { name: "Expires" }));
  await user.click(box().getByRole("checkbox", { name: "Content type" }));
  await user.click(box().getByRole("button", { name: "Move Content type to the left" }));
  await user.click(box().getByRole("button", { name: "Move Content type to the left" }));
  await user.click(box().getByRole("button", { name: "Move Content type to the left" })); // as far as it goes
  await user.click(box().getByRole("button", { name: "Move Updated to the right" }));
  await user.click(box().getByRole("checkbox", { name: "Created" }));
  expect(listed()).toEqual(["+Content type", "+Tags", "+Updated", "+Created", "-Expires"]);
  expect(box().queryByRole("button", { name: /Move Expires/ })).toBeNull();
  expect(kept()).toEqual(["type", "tags", "updated", "created"]);
  await user.click(box().getByRole("button", { name: "Done" }));
  await waitFor(() => expect(heads()).toEqual(["Name", "Content type", "Tags", "Updated", "Created"]));
  expect(screen.getAllByRole("gridcell").slice(1, -1).map((c) => c.textContent)).toEqual(["text/plain", "owner: ada, rotation: quarterly", "40 days ago", "13 months ago"]);
});

test("columns are chosen with the keyboard as well, and the focus stays", async () => {
  keeps(["expires", "updated"]);
  const user = await open("payments-prod");
  await choose(user);
  box().getByRole("button", { name: "Move Updated to the left" }).focus();
  await user.keyboard("{Enter}");
  expect(listed().slice(0, 2)).toEqual(["+Updated", "+Expires"]);
  expect(document.activeElement).toBe(box().getByRole("button", { name: "Move Updated to the left" }));
  await user.keyboard("{Enter}");
  expect(go.SetColumns).toHaveBeenCalledOnce(); // it is the first one already
});

test("the list is never sorted by what cannot be seen", async () => {
  keeps(["expires", "updated"]);
  contents["payments-prod"] = [item(Kind.Secret, "a", { updated: days(-3) }), item(Kind.Secret, "b", { updated: days(-1) })];
  const user = await open("payments-prod");
  await user.click(await screen.findByRole("button", { name: "Updated" }));
  expect(names()).toEqual(["b", "a"]);
  await choose(user);
  await user.click(box().getByRole("checkbox", { name: "Updated" }));
  await waitFor(() => expect(names()).toEqual(["a", "b"]));
  expect(screen.getByRole("columnheader", { name: "Name", hidden: true }).getAttribute("aria-sort")).toBe("ascending");
});

test("sorting by the other columns puts empty ones last", async () => {
  keeps(["type", "tags", "created"]);
  contents["payments-prod"] = [
    item(Kind.Secret, "a", { created: days(-1) }),
    item(Kind.Secret, "b", { created: days(-3), contentType: "text/plain", tags: { owner: "zoe" } }),
    item(Kind.Secret, "c", { created: days(-2), contentType: "application/json", tags: { owner: "ada" } }),
  ];
  const user = await open("payments-prod");
  await user.click(await screen.findByRole("button", { name: "Content type" }));
  expect(names()).toEqual(["c", "b", "a"]);
  await user.click(screen.getByRole("button", { name: "Tags" }));
  expect(names()).toEqual(["c", "b", "a"]);
  await user.click(screen.getByRole("button", { name: "Created" }));
  expect(names()).toEqual(["a", "c", "b"]); // the newest first, as with changes
});

test("a narrow list keeps the column that it is sorted by", async () => {
  keeps(["tags", "created", "expires"]);
  let width = 900;
  const measured = vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockImplementation(() => width);
  const user = await open("payments-prod");
  await user.click(await screen.findByRole("button", { name: "Expires" }));
  width = 420;
  fireEvent.scroll(screen.getByRole("grid"));
  expect(heads()).toEqual(["Name", "Expires"]);
  width = 600;
  fireEvent.scroll(screen.getByRole("grid"));
  expect(heads()).toEqual(["Name", "Tags", "Expires"]); // in the user's order
  measured.mockRestore();
});

test("a narrow list leaves out the last columns", async () => {
  keeps(["tags", "created", "expires"]);
  let width = 0;
  const measured = vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockImplementation(() => width);
  await open("payments-prod");
  const grid = await screen.findByRole("grid");
  const shown = (at: number) => {
    width = at;
    fireEvent.scroll(grid); // which measures as well
    return heads();
  };
  expect(shown(900)).toEqual(["Name", "Tags", "Created", "Expires"]);
  expect(shown(600)).toEqual(["Name", "Tags", "Created"]);
  expect(shown(300)).toEqual(["Name"]);
  // Long names come before empty space in other columns.
  const layout = () => screen.getAllByRole("row")[0].style.gridTemplateColumns;
  shown(1200);
  expect(layout()).toBe("minmax(0px, 1fr) 240px 116px 200px 42px");
  shown(850);
  expect(layout()).toBe("minmax(0px, 1fr) 140px 116px 160px 42px");
  measured.mockRestore();
});

test("columns that cannot be saved", async () => {
  const user = await open("payments-prod");
  go.SetColumns.mockRejectedValueOnce(trouble(Reason.Other, { message: "the disk is full" }));
  await choose(user);
  await user.click(box().getByRole("checkbox", { name: "Tags" }));
  expect((await box().findByRole("alert")).textContent).toContain("The disk is full");
});
