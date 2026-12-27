package app.starmic.tv;

public final class ControlVisibilityTest {
    public static void main(String[] args) {
        ControlVisibility ui = new ControlVisibility();
        ui.update(false, "", "", 300);
        assert ui.opacity(10000)==1;
        ui.update(true, "one", "a", 10000);
        ui.update(true, "one", "a", 12500);
        assert ui.opacity(14500)==1;
        assert ui.opacity(14900)>0 && ui.opacity(14900)<1;
        assert ui.opacity(15000)==0;
        assert ui.wake(15400);
        assert !ui.wake(15500);
        assert ui.opacity(20499)>0;
        assert ui.opacity(20500)==0;
        ui.update(false,"one","a",20800);
        assert ui.opacity(35000)==1;
        ui.update(true,"one","a",36000);
        assert ui.opacity(41000)==0;
        ui.update(true,"two","b",42000);
        assert ui.opacity(42000)==1;
        ui.update(true,"two","c",48000);
        assert ui.opacity(51000)==1;
        System.out.println("Controls timeout, wake, pause, item and playback-instance transitions passed.");
    }
}
