const navigation = document.querySelector(".mobile-navigation");
if (navigation) {
  navigation.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && navigation.open) {
      navigation.open = false;
      navigation.querySelector("summary").focus();
    }
  });
}
